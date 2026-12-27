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
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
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
	// DefaultCPU and DefaultMemory report that nobody chose that number: the template states none, and
	// the standard class has the package's own.
	DefaultCPU, DefaultMemory bool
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
// last held it where that class is gone. It answers false, and the class alone, where neither is, and
// no provider is guessed then, since a Bot moved to another provider leaves its files behind. s.mu is held.
func (s *service) homeLocked(bot *declaration.Bot, attachment declaration.WorkspaceAttachment) (Home, bool) {
	template := attachment.Template
	o, ok := s.objects[v1alpha1.KindBot+"/"+bot.Name]
	if template == nil || !ok {
		return Home{}, false
	}
	home := Home{Class: o.classes[attachment.Name]}
	held, ok := s.homes[o.key()].Attachments[attachment.Name]
	ok = ok && held.Class == home.Class
	if class, declared := s.classLocked(home.Class); declared {
		home.Provider, home.Resources = class.Spec.Provider, class.Spec.Resources
	} else if ok {
		home.Provider, home.Resources = held.Provider, held.Size
	} else {
		return home, false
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
	if home.Class == classOfProvider[HostSandboxProvider] {
		size := defaultSize()
		home.DefaultCPU = stated.CPU == nil && home.Resources.CPU.Cmp(size.CPU) == 0
		home.DefaultMemory = stated.Memory == nil && home.Resources.Memory.Cmp(size.Memory) == 0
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
	home, ok := s.homeLocked(bot, bot.Spec.Workspaces[0])
	if ok {
		return ""
	}

	return noClass(home.Class)
}

func noClass(name string) string {
	return fmt.Sprintf("the place declares no WorkspaceClass %q", name)
}

// holdHomesLocked holds the provider and sizes of every attachment whose class the place has, and the
// disk each states. It reports whether what is held changed. s.mu is held.
func (s *service) holdHomesLocked() bool {
	changed := false
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		o := s.objects[key]
		bot, ok := o.value.(*declaration.Bot)
		if !ok {
			continue
		}
		for _, w := range bot.Spec.Workspaces {
			if w.Template == nil {
				continue
			}
			held, ok := s.homes[key].Attachments[w.Name]
			if !ok || held.Class != o.classes[w.Name] {
				held, ok = keptAttachment{Class: o.classes[w.Name]}, false
			}
			class, declared := s.classLocked(held.Class)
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
		if class, ok := o.classes[attachment]; ok {
			return class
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
			if w.Template == nil || o.classes[w.Name] != "" {
				continue
			}
			o.classes[w.Name] = s.classForLocked(o.key(), w.Name)
			if _, present := s.objects[o.key()]; !present {
				o.defaulted = append(o.defaulted, w.Name)
			}
		}
	case *declaration.Workspace:
		if o.classes[""] == "" {
			o.classes[""] = s.classForLocked(o.key(), "")
		}
	}
}

// withScopesLocked is body, a write of the Bot name, with the scope the place holds of each service
// that body states none for: what the place answers has none, and a client writes back what it read.
// s.mu is held.
func (s *service) withScopesLocked(name string, body []byte) []byte {
	o, ok := s.objects[v1alpha1.KindBot+"/"+name]
	if !ok {
		return body
	}
	held, ok := o.value.(*declaration.Bot)
	if !ok {
		return body
	}
	object, err := decodedObject(body)
	if err != nil {
		// Admission says what is wrong with it.
		return body
	}
	spec, _ := object["spec"].(map[string]any)
	permissions, _ := spec["permissions"].(map[string]any)
	services, _ := permissions["services"].([]any)
	changed := false
	for _, service := range services {
		one, ok := service.(map[string]any)
		if _, stated := one["scope"]; !ok || stated {
			continue
		}
		for _, had := range held.Spec.Permissions.Services {
			if len(had.Scope) > 0 && one["name"] == had.Name && one["server"] == had.Server && one["audience"] == had.Audience {
				one["scope"], changed = had.Scope, true
			}
		}
	}
	if !changed {
		return body
	}

	whole, err := v1alpha1.MarshalDocument(object)
	if err != nil {
		return body
	}

	return whole
}

// decodedObject is one JSON object, each number as it is written.
func decodedObject(document []byte) (map[string]any, error) {
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.UseNumber()
	err := decoder.Decode(&object)

	return object, err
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
		_, declared := s.classLocked(o.classes[w.Name])
		if _, held := s.homes[o.key()].Attachments[w.Name]; !declared && !held {
			s.holdLocked(o.key(), w.Name, keptAttachment{
				Class: o.classes[w.Name], Provider: s.opts.DefaultProvider, Size: defaultSize(),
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

// answered is o as the release before answers it: naming its classes, and without what that release
// does not know.
func answered(o *object) ([]byte, error) {
	document, err := json.Marshal(known(o.value))
	if err != nil {
		return nil, err
	}

	return o.form().Put(document)
}

func (o *object) form() v1alpha1.OldForm { return v1alpha1.OldForm{Classes: o.classes, Pool: o.pool} }

// known is value without what the release before does not know.
func known(value manifest.Object) manifest.Object {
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
	object, err := decodedObject(document)
	if err != nil {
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
		nameClass(spec, o.classes[""])
	case *declaration.Bot:
		workspaces, _ := spec["workspaces"].([]any)
		for i, w := range workspaces {
			one, _ := w.(map[string]any)
			template, ok := one["template"].(map[string]any)
			if ok && i < len(value.Spec.Workspaces) && value.Spec.Workspaces[i].Template != nil {
				nameClass(template, o.classes[value.Spec.Workspaces[i].Name])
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

	return v1alpha1.MarshalDocument(object)
}

// ChosenResources answers the resources of a workspace's spec that somebody chose: a Bot's CPU or memory
// that is the package's standard class's own, which no owner chose, is none. It reads the spec's labels,
// which name the Bot and the attachment, so that no spec changes for it.
func ChosenResources(place Service) func(workspace.Spec) workspace.Resources {
	return func(spec workspace.Spec) workspace.Resources {
		resources := spec.Resources
		home, ok := place.Home(spec.Labels[labelBot], spec.Labels[labelAttachment])
		if !ok {
			return resources
		}
		if home.DefaultCPU {
			resources.CPU = 0
		}
		if home.DefaultMemory {
			resources.MemoryBytes = 0
		}

		return resources
	}
}
