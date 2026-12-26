package v1alpha1

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	apivalidation "k8s.io/apimachinery/pkg/api/validation"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
	sigsjson "sigs.k8s.io/json"
	"sigs.k8s.io/yaml"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
)

// OldForm is what an object of the old form holds that interface 1 has no field for from its release
// 0.18.0 on.
type OldForm struct {
	// Classes are the WorkspaceClasses named: a Bot's by the attachment whose template names it, and a
	// Workspace's own at "".
	Classes map[string]string
	// Pool is the BotPool a Bot names, which means nothing at a PC.
	Pool string
}

// placeholderScope stands where a service states no scope, for interface 1's admission alone.
const placeholderScope = "none"

// ParseObject reads data, one YAML or JSON document, as one object the objects routes take: one of
// interface 1, which may be of the old form, or a WorkspaceClass or a BotPool. A service of the old
// form may state no scope, and the Bot is then answered with none.
func ParseObject(data []byte) (manifest.Object, OldForm, error) {
	object, err := mapping(data)
	if err != nil {
		// Admission says what is wrong with a document that is not one mapping.
		value, err := manifest.Parse(data)

		return value, OldForm{}, err
	}
	if object["apiVersion"] == declaration.GroupVersion.String() {
		switch object["kind"] {
		case KindWorkspaceClass:
			class, err := ParseWorkspaceClass(data)
			if err != nil {
				return nil, OldForm{}, err
			}

			return class, OldForm{}, nil
		case KindBotPool:
			pool, err := parseBotPool(data)
			if err != nil {
				return nil, OldForm{}, err
			}

			return pool, OldForm{}, nil
		}
	}
	form, unscoped, err := take(object)
	if err != nil {
		return nil, OldForm{}, err
	}
	rest, err := MarshalDocument(object)
	if err != nil {
		return nil, OldForm{}, err
	}
	value, err := manifest.Parse(rest)
	if err != nil {
		return nil, OldForm{}, err
	}
	if bot, ok := value.(*declaration.Bot); ok {
		if form.Pool != "" && bot.Spec.Placement == declaration.PlacementDedicated {
			return nil, OldForm{}, errors.New("spec: a Dedicated bot names no pool")
		}
		for _, i := range unscoped {
			bot.Spec.Permissions.Services[i].Scope = nil
		}
	}

	return value, form, nil
}

// mapping is data's one document as a mapping, each number as it is written.
func mapping(data []byte) (map[string]any, error) {
	if !oneDocument(data) {
		return nil, errors.New("the file is not one YAML or JSON document")
	}
	document, err := yaml.YAMLToJSONStrict(data)
	if err != nil {
		return nil, err
	}

	return decoded(document)
}

func decoded(document []byte) (map[string]any, error) {
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return nil, err
	}
	if object == nil {
		return nil, errors.New("the document is not one object")
	}

	return object, nil
}

// MarshalDocument is value as JSON that reads back the same as YAML, which admission reads a document
// as: json.Marshal writes as they are the characters YAML takes only escaped, or folds as a line break.
func MarshalDocument(value any) ([]byte, error) {
	document, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	escaped := make([]byte, 0, len(document))
	// Every one of them stands within a string, since JSON has none outside.
	for _, r := range string(document) {
		if r >= 0x7f && r <= 0x9f || r == 0xfffe || r == 0xffff {
			escaped = fmt.Appendf(escaped, `\u%04x`, r)
		} else {
			escaped = utf8.AppendRune(escaped, r)
		}
	}

	return escaped, nil
}

// take takes the old form's members out of object, and puts a scope at each service that states none,
// answering which those are.
func take(object map[string]any) (OldForm, []int, error) {
	spec, _ := object["spec"].(map[string]any)
	form := OldForm{Classes: map[string]string{}}
	var problems []error
	name := func(on map[string]any, member, path string) string {
		value, present := on[member]
		if !present {
			return ""
		}
		delete(on, member)
		named, ok := value.(string)
		if !ok || len(apivalidation.NameIsDNSSubdomain(named, false)) > 0 {
			problems = append(problems, fmt.Errorf("%s: %v is not a name", path, value))
		}

		return named
	}
	var unscoped []int
	switch object["kind"] {
	case KindWorkspace:
		if class := name(spec, "class", "spec.class"); class != "" {
			form.Classes[""] = class
		}
	case KindBot:
		form.Pool = name(spec, "pool", "spec.pool")
		workspaces, _ := spec["workspaces"].([]any)
		for i, w := range workspaces {
			one, _ := w.(map[string]any)
			template, _ := one["template"].(map[string]any)
			attachment, _ := one["name"].(string)
			if class := name(template, "class", fmt.Sprintf("spec.workspaces[%d].template.class", i)); class != "" {
				form.Classes[attachment] = class
			}
		}
		permissions, _ := spec["permissions"].(map[string]any)
		services, _ := permissions["services"].([]any)
		for i, service := range services {
			one, ok := service.(map[string]any)
			if _, stated := one["scope"]; ok && !stated {
				one["scope"] = []any{placeholderScope}
				unscoped = append(unscoped, i)
			}
		}
	}

	return form, unscoped, errors.Join(problems...)
}

// Put is document, one object in JSON, with the members of f where the old form has them.
func (f OldForm) Put(document []byte) ([]byte, error) {
	object, err := decoded(document)
	if err != nil {
		return nil, err
	}
	spec, ok := object["spec"].(map[string]any)
	if !ok {
		return nil, errors.New("the object has no spec")
	}
	if class := f.Classes[""]; class != "" && object["kind"] == KindWorkspace {
		spec["class"] = class
	}
	if f.Pool != "" {
		spec["pool"] = f.Pool
	}
	workspaces, _ := spec["workspaces"].([]any)
	for _, w := range workspaces {
		one, _ := w.(map[string]any)
		attachment, _ := one["name"].(string)
		template, ok := one["template"].(map[string]any)
		if class := f.Classes[attachment]; ok && class != "" {
			template["class"] = class
		}
	}

	return MarshalDocument(object)
}

// Bot is a Bot as the objects routes carry it: interface 1's, and what the old form holds beside it.
type Bot struct {
	declaration.Bot
	OldForm OldForm
}

// MarshalJSON implements json.Marshaler.
func (b Bot) MarshalJSON() ([]byte, error) {
	document, err := json.Marshal(b.Bot)
	if err != nil {
		return nil, err
	}

	return b.OldForm.Put(document)
}

// UnmarshalJSON implements json.Unmarshaler. As interface 1's own type, it passes over what it does
// not know.
func (b *Bot) UnmarshalJSON(data []byte) error {
	b.Bot, b.OldForm = declaration.Bot{}, OldForm{}
	if err := json.Unmarshal(data, &b.Bot); err != nil {
		return err
	}
	var old struct {
		Spec struct {
			Pool       string `json:"pool"`
			Workspaces []struct {
				Name     string `json:"name"`
				Template struct {
					Class string `json:"class"`
				} `json:"template"`
			} `json:"workspaces"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(data, &old); err != nil {
		return err
	}
	b.OldForm.Pool = old.Spec.Pool
	for _, w := range old.Spec.Workspaces {
		if w.Template.Class != "" {
			b.NameClass(w.Name, w.Template.Class)
		}
	}

	return nil
}

// NameClass has the template of attachment name class, or none where class is empty.
func (b *Bot) NameClass(attachment, class string) {
	// A copy of the Bot may hold the same map.
	classes := map[string]string{}
	for name, held := range b.OldForm.Classes {
		classes[name] = held
	}
	if classes[attachment] = class; class == "" {
		delete(classes, attachment)
	}
	b.OldForm.Classes = classes
}

// KindBotPool is the kind of the old form's set of pods, which means nothing at a PC.
const KindBotPool = "BotPool"

// BotPool is the old form's set of pods the Shared bots that name it run in.
type BotPool struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec BotPoolSpec `json:"spec"`
}

// BotPoolSpec is the declared state of a BotPool.
type BotPoolSpec struct {
	MaxBotsPerPod int32 `json:"maxBotsPerPod"`
}

// DeepCopyObject implements runtime.Object.
func (p *BotPool) DeepCopyObject() runtime.Object {
	out := *p
	p.DeepCopyInto(&out.ObjectMeta)

	return &out
}

func parseBotPool(data []byte) (*BotPool, error) {
	pool := &BotPool{}
	if err := decodeOld(data, pool); err != nil {
		return nil, err
	}
	problems := checkOldMetadata(pool)
	if pool.Spec.MaxBotsPerPod < 1 || pool.Spec.MaxBotsPerPod > 1000 {
		problems = append(problems, field.Invalid(field.NewPath("spec", "maxBotsPerPod"), pool.Spec.MaxBotsPerPod, "1 to 1000"))
	}

	return pool, problems.ToAggregate()
}

// decodeOld reads data, one document, into object, refusing a field object does not have.
func decodeOld(data []byte, object any) error {
	if !oneDocument(data) {
		return errors.New("the file is not one YAML or JSON document")
	}
	document, err := yaml.YAMLToJSONStrict(data)
	if err != nil {
		return err
	}
	strict, err := sigsjson.UnmarshalStrict(document, object)
	if err != nil {
		return err
	}

	return errors.Join(strict...)
}

// checkOldMetadata is what the metadata of a new object breaks.
func checkOldMetadata(object metav1.Object) field.ErrorList {
	problems := apivalidation.ValidateObjectMetaAccessor(object, object.GetNamespace() != "",
		apivalidation.NameIsDNSSubdomain, field.NewPath("metadata"))
	if object.GetResourceVersion() != "" {
		problems = append(problems, field.Forbidden(field.NewPath("metadata", "resourceVersion"), "may not be set on a create"))
	}

	return problems
}
