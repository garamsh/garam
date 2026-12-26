package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
)

// The place keeps its objects in the old form, a template naming a WorkspaceClass, and takes the new
// one too: a template with no class (garam ADR-0442). An object with no class is given one, so that
// everything behind this file reads one form, and the release before reads what is kept.

// HostSandboxProvider and ContainerProvider are the providers a PC links.
const (
	HostSandboxProvider = "host-sandbox"
	ContainerProvider   = "container"
)

// classOfProvider is the WorkspaceClass the packages ship for a provider.
var classOfProvider = map[string]string{HostSandboxProvider: "standard", ContainerProvider: "container"}

// defaultSize is what a new Bot's workspace asks for where nothing states it.
func defaultSize() v1alpha1.WorkspaceResources {
	return v1alpha1.WorkspaceResources{
		CPU: resource.MustParse("2"), Memory: resource.MustParse("4Gi"), Disk: resource.MustParse("20Gi"),
	}
}

// Home is where the workspace of a Bot's attachment is made: the class it names, that class's
// provider, and what the workspace asks for.
type Home struct {
	Class     string
	Provider  string
	Resources v1alpha1.WorkspaceResources
}

// keptHome is what the place holds of one object beside its old form. A daemon that does not know it
// passes over it.
type keptHome struct {
	// Attachments are, by name, the provider and sizes of each of a Bot's attachments as its class
	// last said them.
	Attachments map[string]keptAttachment `json:"attachments,omitempty"`
	// Written is the object's file form as it was written, where the old form has no place for some of
	// it.
	Written []byte `json:"written,omitempty"`
}

type keptAttachment struct {
	Class    string                      `json:"class"`
	Provider string                      `json:"provider"`
	Size     v1alpha1.WorkspaceResources `json:"size"`
	// Disk is the disk the attachment last stated itself, which a later write that states none keeps: a
	// disk nobody stated never changes a disk that exists (garam ADR-0442).
	Disk *resource.Quantity `json:"disk,omitempty"`
}

// classLocked is the place's WorkspaceClass name. s.mu is held.
func (s *service) classLocked(name string) (*v1alpha1.WorkspaceClass, bool) {
	o, ok := s.objects[v1alpha1.KindWorkspaceClass+"/"+name]
	if !ok {
		return nil, false
	}
	class, ok := o.value.(*v1alpha1.WorkspaceClass)

	return class, ok
}

// homeLocked is the home of the Bot's attachment: as the class it names says it, and as the place
// last held it where that class is gone. It answers false where neither is, and no provider is
// guessed then, since a Bot moved to another provider leaves its files behind. s.mu is held.
func (s *service) homeLocked(bot *declaration.Bot, attachment declaration.WorkspaceAttachment) (Home, bool) {
	template := attachment.Template
	if template == nil {
		return Home{}, false
	}
	home := Home{Class: template.Class}
	held, ok := s.homes[v1alpha1.KindBot+"/"+bot.Name].Attachments[attachment.Name]
	ok = ok && held.Class == template.Class
	if class, declared := s.classLocked(template.Class); declared {
		home.Provider, home.Resources = class.Spec.Provider, class.Spec.Resources
	} else if ok {
		home.Provider, home.Resources = held.Provider, held.Size
	} else {
		return Home{}, false
	}
	if ok && held.Disk != nil {
		home.Resources.Disk = *held.Disk
	}
	stated := template.Resources
	if stated.CPU != nil {
		home.Resources.CPU = *stated.CPU
	}
	if stated.Memory != nil {
		home.Resources.Memory = *stated.Memory
	}
	if stated.Disk != nil {
		home.Resources.Disk = *stated.Disk
	}

	return home, true
}

// Home implements Service.
func (s *service) Home(bot, attachment string) (Home, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[v1alpha1.KindBot+"/"+bot]
	if !ok {
		return Home{}, false
	}
	declared, ok := o.value.(*declaration.Bot)
	if !ok {
		return Home{}, false
	}
	for _, w := range declared.Spec.Workspaces {
		if w.Name == attachment {
			return s.homeLocked(declared, w)
		}
	}

	return Home{}, false
}

// homelessLocked is why the Bot's workspace, the first attachment's, is on no provider the place can
// tell, and empty where it can or the Bot asks for none. s.mu is held.
func (s *service) homelessLocked(bot *declaration.Bot) string {
	if len(bot.Spec.Workspaces) == 0 || bot.Spec.Workspaces[0].Template == nil {
		return ""
	}
	if _, ok := s.homeLocked(bot, bot.Spec.Workspaces[0]); ok {
		return ""
	}

	return noClass(bot.Spec.Workspaces[0].Template.Class)
}

func noClass(name string) string {
	return fmt.Sprintf("the place declares no WorkspaceClass %q", name)
}

// holdHomesLocked holds the provider and sizes of every attachment whose class the place has, and the
// disk each states. It reports whether what is held changed. s.mu is held.
func (s *service) holdHomesLocked() bool {
	changed := false
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		bot, ok := s.objects[key].value.(*declaration.Bot)
		if !ok {
			continue
		}
		for _, w := range bot.Spec.Workspaces {
			if w.Template == nil {
				continue
			}
			held, ok := s.homes[key].Attachments[w.Name]
			if !ok || held.Class != w.Template.Class {
				held, ok = keptAttachment{Class: w.Template.Class}, false
			}
			class, declared := s.classLocked(w.Template.Class)
			if declared {
				held.Provider, held.Size = class.Spec.Provider, class.Spec.Resources
			}
			if w.Template.Resources.Disk != nil {
				held.Disk = w.Template.Resources.Disk
			}
			if declared || ok {
				changed = s.holdLocked(key, w.Name, held) || changed
			}
		}
	}

	return changed
}

func (s *service) holdLocked(key, attachment string, held keptAttachment) bool {
	home := s.homes[key]
	was, ok := home.Attachments[attachment]
	if ok && was.Class == held.Class && was.Provider == held.Provider && sameSize(was.Size, held.Size) && sameQuantity(was.Disk, held.Disk) {
		return false
	}
	attachments := maps.Clone(home.Attachments)
	if attachments == nil {
		attachments = map[string]keptAttachment{}
	}
	attachments[attachment] = held
	home.Attachments = attachments
	s.homes[key] = home

	return true
}

func sameSize(a, b v1alpha1.WorkspaceResources) bool {
	return a.CPU.Cmp(b.CPU) == 0 && a.Memory.Cmp(b.Memory) == 0 && a.Disk.Cmp(b.Disk) == 0
}

func sameQuantity(a, b *resource.Quantity) bool {
	if a == nil || b == nil {
		return a == b
	}

	return a.Cmp(*b) == 0
}

// classForLocked is the class of a template that names none: the one the object's attachment has,
// and for a new one a class of the daemon's default provider. s.mu is held.
func (s *service) classForLocked(key, attachment string) string {
	if o, ok := s.objects[key]; ok {
		if bot, ok := o.value.(*declaration.Bot); ok {
			for _, w := range bot.Spec.Workspaces {
				if w.Name == attachment && w.Template != nil {
					return w.Template.Class
				}
			}
		}
		if ws, ok := o.value.(*declaration.Workspace); ok {
			return ws.Spec.Class
		}
	}
	if held, ok := s.homes[key].Attachments[attachment]; ok {
		return held.Class
	}
	provider := s.opts.DefaultProvider
	if class, ok := s.classLocked(classOfProvider[provider]); ok && class.Spec.Provider == provider {
		return class.Name
	}
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		if class, ok := s.objects[key].value.(*v1alpha1.WorkspaceClass); ok && class.Spec.Provider == provider {
			return class.Name
		}
	}

	// The place declares no class of the provider yet: the one its package ships.
	return classOfProvider[provider]
}

// nameClassesLocked gives each template of o that names no class the one it has at this place, and
// notes those of a new Bot whose class the place does not declare, which holdDefaultsLocked holds. s.mu
// is held.
func (s *service) nameClassesLocked(o *object) {
	switch value := o.value.(type) {
	case *declaration.Bot:
		for _, w := range value.Spec.Workspaces {
			if w.Template == nil || w.Template.Class != "" {
				continue
			}
			w.Template.Class = s.classForLocked(o.key(), w.Name)
			if _, present := s.objects[o.key()]; !present {
				o.defaulted = append(o.defaulted, w.Name)
			}
		}
	case *declaration.Workspace:
		if value.Spec.Class == "" {
			value.Spec.Class = s.classForLocked(o.key(), "")
		}
	}
}

// holdDefaultsLocked holds the daemon's own provider and sizes for each attachment o left to the place,
// where no class of the place says them and none are held. s.mu is held.
func (s *service) holdDefaultsLocked(o *object) {
	bot, ok := o.value.(*declaration.Bot)
	if !ok {
		return
	}
	for _, w := range bot.Spec.Workspaces {
		if !slices.Contains(o.defaulted, w.Name) {
			continue
		}
		_, declared := s.classLocked(w.Template.Class)
		if _, held := s.homes[o.key()].Attachments[w.Name]; !declared && !held {
			s.holdLocked(o.key(), w.Name, keptAttachment{
				Class: w.Template.Class, Provider: s.opts.DefaultProvider, Size: defaultSize(),
			})
		}
	}
}

// admitWrittenLocked admits what was written of the object whose old form
// was admitted as old. A template that names no class takes old's: asked
// anew, a class that is gone would give way to the daemon's default, whose
// provider holds none of the Bot's files. s.mu is held.
func (s *service) admitWrittenLocked(old *object, written []byte) (*object, error) {
	held := s.objects[old.key()]
	s.objects[old.key()] = old
	defer s.restore(old.key(), held)

	return s.admit(written)
}

// answered is o as the release before answers it: without what that release does not know.
func answered(value manifest.Object) manifest.Object {
	switch value := value.(type) {
	case *declaration.Bot:
		old := value.DeepCopy()
		for _, w := range old.Spec.Workspaces {
			if w.Template != nil {
				w.Template.Resources = declaration.ResourceRequests{}
			}
		}
		old.Spec.Permissions.Internet = ""
		for i := range old.Spec.Permissions.Services {
			old.Spec.Permissions.Services[i].Scope = nil
		}

		return old
	case *declaration.Workspace:
		old := value.DeepCopy()
		old.Spec.Resources = declaration.ResourceRequests{}

		return old
	}

	return value
}

// oldForm is o's source as the release before reads it: each template names its class, and what that
// release does not know is left out. It answers source itself where that is so already.
func oldForm(o *object) ([]byte, error) {
	if o.kind != v1alpha1.KindBot && o.kind != v1alpha1.KindWorkspace {
		return o.source, nil
	}
	document, err := yaml.YAMLToJSON(o.source)
	if err != nil {
		return nil, err
	}
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return nil, err
	}
	spec, ok := object["spec"].(map[string]any)
	if !ok {
		return nil, errors.New("the object has no spec")
	}
	changed := false
	drop := func(from map[string]any, name string) {
		if _, ok := from[name]; ok {
			delete(from, name)
			changed = true
		}
	}
	nameClass := func(on map[string]any, class string) {
		if on["class"] != class {
			on["class"] = class
			changed = true
		}
		drop(on, "resources")
	}
	switch value := o.value.(type) {
	case *declaration.Workspace:
		nameClass(spec, value.Spec.Class)
	case *declaration.Bot:
		workspaces, _ := spec["workspaces"].([]any)
		for i, w := range workspaces {
			one, _ := w.(map[string]any)
			template, ok := one["template"].(map[string]any)
			if ok && i < len(value.Spec.Workspaces) && value.Spec.Workspaces[i].Template != nil {
				nameClass(template, value.Spec.Workspaces[i].Template.Class)
			}
		}
		if permissions, ok := spec["permissions"].(map[string]any); ok {
			drop(permissions, "internet")
			services, _ := permissions["services"].([]any)
			for _, service := range services {
				if one, ok := service.(map[string]any); ok {
					drop(one, "scope")
				}
			}
		}
	}
	if !changed {
		return o.source, nil
	}

	return json.Marshal(object)
}
