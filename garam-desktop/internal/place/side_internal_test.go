package place

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// How a worker's Bot comes by each field of its lead's: as its lead has
// it, or as its own, which the lead's never reaches.
const (
	carried = "carried"
	itsOwn  = "its own"
)

// workerFields is every field of a Bot's spec. One that is added to a
// Bot is put here by whoever decided whether a worker has it.
var workerFields = map[string]string{
	"Persona.Role":         carried,
	"Persona.Instructions": itsOwn,
	"Persona.Soul":         itsOwn,
	// The skills are carried and the rest is not, which
	// TestWorkerBot_HasTheSkillsOfItsLeadAndNoOtherFile holds.
	"Persona.Config":       itsOwn,
	"Agent.Harness":        carried,
	"Agent.Model":          carried,
	"Agent.WorkerModel":    carried,
	"Agent.Accounts":       carried,
	"Agent.Auth":           carried,
	"Agent.PaidKeys":       carried,
	"Agent.Confined":       carried,
	"Permissions.Tools":    itsOwn,
	"Permissions.Secrets":  itsOwn,
	"Permissions.Egress":   carried,
	"Permissions.Internet": carried,
	"Permissions.Services": itsOwn,
	// Its lead's resources are carried, which
	// TestWorkerBot_IsHeldToTheResourcesOfItsLead holds.
	"Workspaces":       itsOwn,
	"Placement":        itsOwn,
	"WorkspaceStart":   itsOwn,
	"WorkspaceStop":    itsOwn,
	"WorkspaceRestart": itsOwn,
	"Plugins":          itsOwn,
	"ScreenTargets":    itsOwn,
	"WorksFor":         itsOwn,
}

// leaves calls with for each field of a spec, those of Persona, Agent
// and Permissions one by one.
func leaves(spec any, with func(name string, value reflect.Value)) {
	parted := map[string]bool{"Persona": true, "Agent": true, "Permissions": true}
	v := reflect.ValueOf(spec).Elem()
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		if !parted[name] {
			with(name, v.Field(i))
			continue
		}
		for j := range v.Field(i).NumField() {
			with(name+"."+v.Field(i).Type().Field(j).Name, v.Field(i).Field(j))
		}
	}
}

// fill sets value to something that is not zero.
func fill(t *testing.T, name string, value reflect.Value) {
	t.Helper()
	switch value.Kind() {
	case reflect.String:
		value.SetString("lead")
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		if value.Index(0).Kind() == reflect.String {
			value.Index(0).SetString("lead")
		}
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		if at, ok := value.Interface().(*metav1.Time); ok {
			at.Time = time.Unix(1, 0)
		}
	default:
		require.Fail(t, "fill does not know the kind of a field", "%s is a %s", name, value.Kind())
	}
}

func TestWorkerBot_HasOfItsLeadWhatIsNamedAlone(t *testing.T) {
	lead := Described{Name: "mira"}
	leaves(&lead.object.Spec, func(name string, value reflect.Value) { fill(t, name, value) })

	worker := workerBot("worker-1", lead, "", "")

	was := map[string]any{}
	leaves(&lead.object.Spec, func(name string, value reflect.Value) { was[name] = value.Interface() })
	seen := map[string]bool{}
	leaves(&worker.Spec, func(name string, value reflect.Value) {
		seen[name] = true
		switch workerFields[name] {
		case carried:
			assert.Equal(t, was[name], value.Interface(), name)
		case itsOwn:
			assert.NotEqual(t, was[name], value.Interface(), name)
		default:
			assert.Fail(t, "a field of a Bot is named neither carried nor its own", name)
		}
	})
	assert.Len(t, seen, len(workerFields), "a field that is named and that a Bot has no more")
}

func TestWorkerBot_HasTheSkillsOfItsLeadAndNoOtherFile(t *testing.T) {
	lead := Described{}
	skill := declared.ConfigFile{Path: "skills/report/SKILL.md", Content: "How."}
	lead.object.Spec.Persona.Config = []declared.ConfigFile{skill, {Path: guideFile, Content: "Speak."}, {Path: "settings.json", Content: "{}"}}

	worker := workerBot("worker-1", lead, "You do one piece of work.", "")

	assert.Equal(t, []declared.ConfigFile{skill}, worker.Spec.Persona.Config)
	assert.Equal(t, "You do one piece of work.", worker.Spec.Persona.Instructions)
}

func TestWorkerBot_IsHeldToTheResourcesOfItsLead(t *testing.T) {
	lead := Described{}
	memory := resource.MustParse("2Gi")
	lead.object.Spec.Workspaces = []declared.WorkspaceAttachment{{Name: "main", Template: &declared.WorkspaceTemplate{
		Resources: declared.ResourceRequests{Memory: &memory},
	}}}

	worker := workerBot("worker-1", lead, "", "")

	assert.Equal(t, []declared.WorkspaceAttachment{{Name: homeWorkspace, Template: &declared.WorkspaceTemplate{
		Resources: declared.ResourceRequests{Memory: &memory}, Lifetime: declared.LifetimeBot,
	}}}, worker.Spec.Workspaces)
}

// A model that is asked for is the one its tasks run on too.
func TestWorkerBot_RunsOnTheModelAskedFor(t *testing.T) {
	lead := Described{}
	lead.object.Spec.Agent = declared.Agent{Harness: "claude-code", Model: "one", WorkerModel: "two"}

	worker := workerBot("worker-1", lead, "", "three")

	assert.Equal(t, declared.Agent{Harness: "claude-code", Model: "three"}, worker.Spec.Agent)
}

func TestWorkerBot_RequiresASandboxAndWorksForItsLead(t *testing.T) {
	worker := workerBot("worker-1", Described{Name: "mira"}, "", "")

	assert.Equal(t, map[string]string{v1alpha1.SandboxAnnotation: "true"}, worker.Annotations)
	assert.Equal(t, &declared.WorksFor{Bot: "mira", As: declared.WorksAsWorker}, worker.Spec.WorksFor)
	assert.Equal(t, KindHostSandbox.Class(), worker.OldForm.Classes[homeWorkspace])
}

// chatFields is every field of a Bot's spec, as workerFields is. A chat is
// the Bot itself, so one that is not carried is one that says whose chat
// it is.
func chatFields() map[string]string {
	fields := map[string]string{}
	for name := range workerFields {
		fields[name] = carried
	}
	fields["WorksFor"] = itsOwn
	return fields
}

func TestChatBot_HasAllOfItsBot(t *testing.T) {
	lead := Described{Name: "mira"}
	leaves(&lead.object.Spec, func(name string, value reflect.Value) { fill(t, name, value) })

	chat := chatBot("chat-1", lead)

	fields, was := chatFields(), map[string]any{}
	leaves(&lead.object.Spec, func(name string, value reflect.Value) { was[name] = value.Interface() })
	seen := map[string]bool{}
	leaves(&chat.Spec, func(name string, value reflect.Value) {
		seen[name] = true
		switch fields[name] {
		case carried:
			assert.Equal(t, was[name], value.Interface(), name)
		case itsOwn:
			assert.NotEqual(t, was[name], value.Interface(), name)
		default:
			assert.Fail(t, "a field of a Bot is named neither carried nor its own", name)
		}
	})
	assert.Len(t, seen, len(fields))
}

func TestChatBot_IsHeldAsItsBotAndWorksForIt(t *testing.T) {
	lead := Described{Name: "mira"}
	lead.object.Annotations = map[string]string{v1alpha1.SandboxAnnotation: "true", annotationDeclaration: "d1"}
	lead.object.OldForm.Classes = map[string]string{homeWorkspace: KindHostSandbox.Class()}

	chat := chatBot("chat-1", lead)

	assert.Equal(t, map[string]string{v1alpha1.SandboxAnnotation: "true"}, chat.Annotations)
	assert.Equal(t, lead.object.OldForm.Classes, chat.OldForm.Classes)
	assert.Equal(t, &declared.WorksFor{Bot: "mira", As: declared.WorksAsChat}, chat.Spec.WorksFor)
	assert.Empty(t, chatBot("chat-2", Described{Name: "mira"}).Annotations)
}
