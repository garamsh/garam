package daemon

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/kube-openapi/pkg/validation/spec"
	"k8s.io/kube-openapi/pkg/validation/strfmt"
	"k8s.io/kube-openapi/pkg/validation/validate"
	"sigs.k8s.io/yaml"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
)

// testdata/v0.1.4 is what the daemon of the tag v0.1.4 kept and made: its state.json with a Bot on
// the class standard, on container, on a class a person made and on a class the place has no more,
// and the workspaces it made for the first three, by Bot.
type oldWorkspace struct {
	Provider string
	Name     workspace.Name
	Spec     workspace.Spec
}

var oldBots = []string{"ada", "cy", "dee", "eve"}

// recorded is workspacefake that notes what it is asked to make and to delete. asked is every Delete;
// deleted is those that took a workspace away.
type recorded struct {
	*workspacefake.Provider
	created map[workspace.Name]workspace.Spec
	asked   []workspace.Name
	deleted []workspace.Name
}

func (p *recorded) Create(ctx context.Context, name workspace.Name, spec workspace.Spec) (workspace.Workspace, bool, error) {
	p.created[name] = spec

	return p.Provider.Create(ctx, name, spec)
}

func (p *recorded) Delete(ctx context.Context, name workspace.Name) error {
	p.asked = append(p.asked, name)
	// The fake answers a Delete of a name it does not hold with no error.
	if _, err := p.Get(ctx, name); err == nil {
		p.deleted = append(p.deleted, name)
	}

	return p.Provider.Delete(ctx, name)
}

// oldPlace is a place over the state and the workspaces v0.1.4 left.
type oldPlace struct {
	dir       string
	options   Options
	made      map[string]oldWorkspace
	providers map[string]*recorded
}

func newOldPlace(t *testing.T) *oldPlace {
	t.Helper()
	dir := t.TempDir()
	p := &oldPlace{dir: dir, providers: map[string]*recorded{
		"container":    {Provider: workspacefake.New(workspace.Capabilities{Labels: true}), created: map[workspace.Name]workspace.Spec{}},
		"host-sandbox": {Provider: workspacefake.New(workspace.Capabilities{Labels: true, HostTools: true}), created: map[workspace.Name]workspace.Spec{}},
	}}
	data, err := os.ReadFile("testdata/v0.1.4/workspaces.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &p.made))
	for _, w := range p.made {
		_, _, err := p.providers[w.Provider].Provider.Create(t.Context(), w.Name, w.Spec)
		require.NoError(t, err)
	}
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "state"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "declarations"), 0o700))
	state, err := os.ReadFile("testdata/v0.1.4/state.json")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "state", "state.json"), state, 0o600))
	// The two files the package installs, which an upgrade keeps.
	for _, name := range []string{"workspaceclass.yaml", "workspaceclass-container.yaml"} {
		data, err := os.ReadFile(filepath.Join("../../packaging", name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "declarations", name), data, 0o600))
	}
	p.options = Options{
		StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir: filepath.Join(dir, "bindings"), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		WorkspaceProviders: map[string]map[string]string{
			"container":    {"claude-code": "registry.example/claude-code@sha256:" + strings.Repeat("0", 64)},
			"host-sandbox": {"claude-code": ""},
		},
	}

	return p
}

func (p *oldPlace) start(t *testing.T) Service {
	t.Helper()
	svc, err := NewService(p.options)
	require.NoError(t, err)

	return svc
}

func (p *oldPlace) deletesAsked() int {
	n := 0
	for _, provider := range p.providers {
		n += len(provider.asked)
	}

	return n
}

// acquireAll has each Bot but eve take its workspace, then eve, and answers eve's status and how
// many Deletes eve's call asked.
func (p *oldPlace) acquireAll(t *testing.T, svc Service) (status, deletes int) {
	t.Helper()
	place := &onePlace{key: newKey(t), Service: svc}
	var providers []WorkspaceProvider
	for name, provider := range p.providers {
		providers = append(providers, WorkspaceProvider{Name: name, Provider: provider, Images: p.options.WorkspaceProviders[name]})
	}
	server, err := NewAccessServer(AccessOptions{
		Places: place, Origin: testOrigin, Workspaces: providers, Logger: p.options.Logger,
	})
	require.NoError(t, err)
	s := server.(*accessServer)
	inner := s.handler
	for _, bot := range oldBots {
		info, ok, err := svc.AccessBot(bot)
		require.NoError(t, err)
		require.True(t, ok, "the place still has %s", bot)
		place.uid = info.UID
		s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set(access.HeaderBot, bot)
			inner.ServeHTTP(w, r)
		})
		before := p.deletesAsked()
		response := send(t, s, place, newKey(t), http.MethodPut, access.WorkspacesPath+"home")
		if bot == "eve" {
			status, deletes = response.Code, p.deletesAsked()-before

			continue
		}
		require.Equal(t, http.StatusOK, response.Code, "%s: %s", bot, response.Body)
	}

	return status, deletes
}

func botUIDs(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var kept struct {
		BotUIDs map[string]string `json:"botUids"`
	}
	require.NoError(t, json.Unmarshal(data, &kept))

	return kept.BotUIDs
}

// A daemon that takes over from v0.1.4 keeps every Bot, its identity and its workspace as they were,
// and takes no workspace away (garam ADR-0442). An acquire asks the other providers to delete the
// name it takes, as v0.1.4 does; none of them holds it.
func TestTheStateOfV014IsTakenOverAsItIs(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	objects, err := svc.Objects(v1alpha1.KindBot)
	require.NoError(t, err)
	require.Len(t, objects, len(oldBots))

	assert.Zero(t, p.deletesAsked(), "a start asks no Delete")

	status, deletes := p.acquireAll(t, svc)

	assert.NotEqual(t, http.StatusOK, status, "no provider is guessed for a Bot whose class is gone")
	assert.Zero(t, deletes, "nothing is asked to be deleted for it")
	assert.Equal(t, botUIDs(t, "testdata/v0.1.4/state.json"), botUIDs(t, filepath.Join(p.dir, "state", "state.json")))
	for name, provider := range p.providers {
		assert.Empty(t, provider.deleted, "nothing is deleted at %s", name)
		made, err := provider.List(t.Context())
		require.NoError(t, err)
		var want []workspace.Name
		for _, w := range p.made {
			if w.Provider == name {
				want = append(want, w.Name)
			}
		}
		var got []workspace.Name
		for _, w := range made {
			got = append(got, w.Name)
		}
		assert.ElementsMatch(t, want, got, "the workspaces at %s", name)
	}
	for bot, w := range p.made {
		assert.Equal(t, w.Spec, p.providers[w.Provider].created[w.Name], "%s is asked for as before", bot)
	}
	_, ok := svc.Home("eve", "home")
	assert.False(t, ok)
}

// putHome writes a Bot with one workspace, home: template is that workspace's template and permissions
// the Bot's, both JSON objects.
func putHome(t *testing.T, svc Service, name, template, permissions string) {
	t.Helper()
	if permissions == "" {
		permissions = "{}"
	}
	_, _, err := svc.PutObject(v1alpha1.KindBot, name, []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"`+name+`"},"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"home","template":`+template+`}],"permissions":`+permissions+`}}`), Precondition{})
	require.NoError(t, err)
}

const newTemplate = `{"lifetime":"Bot","resources":{"cpu":"4","disk":"30Gi"}}`

const newPermissions = `{"internet":"Listed","services":[{"name":"codehub","server":"https://codehub.example",` +
	`"audience":"codehub","scope":["repo"]}]}`

type answeredBot struct {
	Spec struct {
		Workspaces []struct {
			Template struct {
				Class     string         `json:"class"`
				Resources map[string]any `json:"resources"`
			} `json:"template"`
		} `json:"workspaces"`
		Permissions struct {
			Internet string `json:"internet"`
			Services []struct {
				Scope []string `json:"scope"`
			} `json:"services"`
		} `json:"permissions"`
	} `json:"spec"`
	Status struct {
		Conditions []struct {
			Type    string `json:"type"`
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"conditions"`
	} `json:"status"`
}

func answeredOf(t *testing.T, svc Service, name string) answeredBot {
	t.Helper()
	entry, err := svc.Object(v1alpha1.KindBot, name)
	require.NoError(t, err)
	var a answeredBot
	require.NoError(t, json.Unmarshal(entry.Object, &a))

	return a
}

func homeOf(t *testing.T, svc Service, bot string) Home {
	t.Helper()
	h, ok := svc.Home(bot, "home")
	require.True(t, ok, "%s has a home", bot)

	return h
}

func said(h Home) string {
	// A Quantity's String has a pointer receiver.
	return h.Class + " " + h.Provider + " " + h.Resources.CPU.String() + " " + h.Resources.Memory.String() + " " + h.Resources.Disk.String()
}

// Both forms are taken and the old one is answered; what the old one has no place for is held all
// the same, over a restart too.
func TestBothFormsAreTakenAndTheOldOneIsAnswered(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", newTemplate, newPermissions)
	putHome(t, svc, "gus", `{"class":"container","lifetime":"Bot"}`, "")

	for _, again := range []string{"as written", "after a restart"} {
		answered := answeredOf(t, svc, "fay")
		assert.Equal(t, "standard", answered.Spec.Workspaces[0].Template.Class, again)
		assert.Empty(t, answered.Spec.Workspaces[0].Template.Resources, again)
		assert.Empty(t, answered.Spec.Permissions.Internet, again)
		require.Len(t, answered.Spec.Permissions.Services, 1, again)
		assert.Empty(t, answered.Spec.Permissions.Services[0].Scope, again)
		assert.Equal(t, "standard host-sandbox 4 4Gi 30Gi", said(homeOf(t, svc, "fay")), again)
		assert.Equal(t, "container container 2 4Gi 20Gi", said(homeOf(t, svc, "gus")), again)
		held := svc.(*service).objects["Bot/fay"].value.(*declaration.Bot)
		assert.Equal(t, declaration.InternetListed, held.Spec.Permissions.Internet, again)
		assert.Equal(t, []string{"repo"}, held.Spec.Permissions.Services[0].Scope, again)
		svc = p.start(t)
	}
}

func TestANewBotThatNamesNoClassGetsTheDaemonsProvider(t *testing.T) {
	p := newOldPlace(t)
	p.options.DefaultProvider = ContainerProvider
	svc := p.start(t)
	putHome(t, svc, "fay", `{"lifetime":"Bot"}`, "")
	assert.Equal(t, "container container 2 4Gi 20Gi", said(homeOf(t, svc, "fay")))
	// A Bot the place has keeps its own, whatever the daemon's default.
	putHome(t, svc, "ada", `{"lifetime":"Bot"}`, "")
	assert.Equal(t, "standard host-sandbox 2 4Gi 20Gi", said(homeOf(t, svc, "ada")))
}

// A place that declares no class of the daemon's provider still makes a new Bot's workspace, at the
// daemon's sizes, and holds that over a restart.
func TestANewBotNeedsNoDeclaredClass(t *testing.T) {
	p := newOldPlace(t)
	require.NoError(t, os.RemoveAll(p.options.DeclarationsDir))
	require.NoError(t, os.Remove(filepath.Join(p.options.StateDir, "state.json")))
	svc := p.start(t)
	putHome(t, svc, "fay", `{"lifetime":"Bot"}`, "")
	for range 2 {
		assert.Equal(t, "standard host-sandbox 2 4Gi 20Gi", said(homeOf(t, svc, "fay")))
		svc = p.start(t)
	}
	// Control: one that names a class the place lacks is given no provider.
	putHome(t, svc, "gus", `{"class":"standard","lifetime":"Bot"}`, "")
	_, ok := svc.Home("gus", "home")
	assert.False(t, ok)
}

// A disk once stated stays where a later write states none: the workspace is not made again.
func TestADiskOnceStatedIsKept(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", newTemplate, "")
	putHome(t, svc, "fay", `{"lifetime":"Bot"}`, "")
	for range 2 {
		assert.Equal(t, "standard host-sandbox 2 4Gi 30Gi", said(homeOf(t, svc, "fay")))
		svc = p.start(t)
	}
	// Control: a disk stated again is taken.
	putHome(t, svc, "fay", `{"lifetime":"Bot","resources":{"disk":"40Gi"}}`, "")
	disk := homeOf(t, svc, "fay").Resources.Disk
	assert.Equal(t, "40Gi", disk.String())
}

// A Bot deleted takes what was held of it with it.
func TestADeletedBotLeavesNothingHeld(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", newTemplate, "")
	require.NoError(t, svc.DeleteObject(v1alpha1.KindBot, "fay", "", Precondition{}))
	putHome(t, svc, "fay", `{"lifetime":"Bot"}`, "")
	assert.Equal(t, "standard host-sandbox 2 4Gi 20Gi", said(homeOf(t, svc, "fay")))
}

// A Bot whose class the place loses keeps the provider and sizes the class last said; one whose class
// was never there is given none, stays listed and says why.
func TestAClassThatIsGone(t *testing.T) {
	p := newOldPlace(t)
	p.start(t)
	require.NoError(t, os.Remove(filepath.Join(p.options.DeclarationsDir, "workspaceclass.yaml")))
	svc := p.start(t)
	_, err := svc.Object(v1alpha1.KindWorkspaceClass, "standard")
	require.Error(t, err, "the place lost the class")
	for range 2 {
		assert.Equal(t, "standard host-sandbox 2 4Gi 20Gi", said(homeOf(t, svc, "ada")))
		svc = p.start(t)
	}

	_, ok := svc.Home("eve", "home")
	assert.False(t, ok)
	conditions := answeredOf(t, svc, "eve").Status.Conditions
	require.NotEmpty(t, conditions)
	assert.Equal(t, reasonNoWorkspace, conditions[0].Reason)
	assert.Equal(t, `the place declares no WorkspaceClass "gone"`, conditions[0].Message)

	// A write that names no class keeps the one the object has, so none is guessed by it either.
	putHome(t, svc, "eve", `{"lifetime":"Bot"}`, "")
	assert.Equal(t, "gone", answeredOf(t, svc, "eve").Spec.Workspaces[0].Template.Class)
	_, ok = svc.Home("eve", "home")
	assert.False(t, ok)
	for _, spec := range []string{`{"class":"big"}`, `{}`} {
		_, _, err = svc.PutObject(v1alpha1.KindWorkspace, "shared", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1",`+
			`"kind":"Workspace","metadata":{"name":"shared"},"spec":`+spec+`}`), Precondition{})
		require.NoError(t, err)
	}
	entry, err := svc.Object(v1alpha1.KindWorkspace, "shared")
	require.NoError(t, err)
	assert.Contains(t, string(entry.Object), `"class":"big"`)
}

// What the daemon keeps is what v0.1.4 reads: every object is admitted by that release's schema of
// its kind, with no field it does not name, so it drops none at its start.
func TestWhatIsKeptIsAdmittedByV014(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", newTemplate, newPermissions)
	putHome(t, svc, "ada", newTemplate, newPermissions)
	_, _, err := svc.PutObject(v1alpha1.KindWorkspace, "shared", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Workspace",`+
		`"metadata":{"name":"shared"},"spec":{"resources":{"disk":"5Gi"}}}`), Precondition{})
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(p.options.StateDir, "state.json"))
	require.NoError(t, err)
	var kept struct {
		Objects []struct {
			Source []byte `json:"source"`
		} `json:"objects"`
	}
	require.NoError(t, json.Unmarshal(data, &kept))
	schemas := schemasOfV014(t)
	var names []string
	for _, o := range kept.Objects {
		var object map[string]any
		require.NoError(t, yaml.Unmarshal(o.Source, &object))
		kind, _ := object["kind"].(string)
		metadata, _ := object["metadata"].(map[string]any)
		name, _ := metadata["name"].(string)
		names = append(names, kind+"/"+name)
		schema := schemas[kind]
		require.NotNil(t, schema, kind)
		assert.Empty(t, unnamed(schema, "spec", object["spec"]), "%s/%s", kind, name)
		spec := schema.Properties["spec"]
		assert.Empty(t, validate.NewSchemaValidator(&spec, nil, "spec", strfmt.Default).Validate(object["spec"]).Errors,
			"%s/%s", kind, name)
	}
	assert.Subset(t, names, []string{"Bot/ada", "Bot/cy", "Bot/dee", "Bot/eve", "Bot/fay", "Workspace/shared", "WorkspaceClass/big"})
}

func schemasOfV014(t *testing.T) map[string]*spec.Schema {
	t.Helper()
	files, err := filepath.Glob("testdata/v0.1.4/crds/*.yaml")
	require.NoError(t, err)
	require.Len(t, files, 4)
	schemas := map[string]*spec.Schema{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		var d struct {
			Spec struct {
				Names struct {
					Kind string `json:"kind"`
				} `json:"names"`
				Versions []struct {
					Schema struct {
						OpenAPIV3Schema *spec.Schema `json:"openAPIV3Schema"`
					} `json:"schema"`
				} `json:"versions"`
			} `json:"spec"`
		}
		require.NoError(t, yaml.Unmarshal(data, &d))
		schemas[d.Spec.Names.Kind] = d.Spec.Versions[0].Schema.OpenAPIV3Schema
	}

	return schemas
}

// unnamed are the fields of value that schema does not name.
func unnamed(schema *spec.Schema, path string, value any) []string {
	if path == "spec" {
		property := schema.Properties["spec"]
		schema = &property
	}
	var found []string
	switch value := value.(type) {
	case map[string]any:
		if schema.AdditionalProperties != nil || len(schema.Properties) == 0 {
			return nil
		}
		for name, child := range value {
			property, ok := schema.Properties[name]
			if !ok {
				found = append(found, path+"."+name)

				continue
			}
			found = append(found, unnamed(&property, path+"."+name, child)...)
		}
	case []any:
		if schema.Items != nil && schema.Items.Schema != nil {
			for _, item := range value {
				found = append(found, unnamed(schema.Items.Schema, path+"[]", item)...)
			}
		}
	}

	return found
}

// A write that names no class keeps the one the object has over a restart
// too, though the place declares it no more: the daemon's default would
// name another provider, and the next acquire would delete the Bot's
// workspace at the one that holds its files.
func TestAClassLeftOutOfAWriteSurvivesARestart(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "eve", `{"lifetime":"Bot"}`, "")
	putWorkspace := func(spec string) {
		_, _, err := svc.PutObject(v1alpha1.KindWorkspace, "shared", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1",`+
			`"kind":"Workspace","metadata":{"name":"shared"},"spec":`+spec+`}`), Precondition{})
		require.NoError(t, err)
	}
	putWorkspace(`{"class":"big"}`)
	require.NoError(t, svc.DeleteObject(v1alpha1.KindWorkspaceClass, "big", "", Precondition{}))
	putWorkspace(`{}`)

	svc = p.start(t)

	assert.Equal(t, "gone", answeredOf(t, svc, "eve").Spec.Workspaces[0].Template.Class)
	_, ok := svc.Home("eve", "home")
	assert.False(t, ok)
	entry, err := svc.Object(v1alpha1.KindWorkspace, "shared")
	require.NoError(t, err)
	assert.Contains(t, string(entry.Object), `"class":"big"`)
	_, deletes := p.acquireAll(t, svc)
	assert.Zero(t, deletes, "eve's acquire asks no Delete")
	for _, provider := range p.providers {
		assert.Empty(t, provider.deleted)
	}
}

// A write that is not kept leaves what the place holds of the Bot's home
// as it was.
func TestAWriteThatIsNotKeptLeavesTheHome(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", `{"lifetime":"Bot"}`, "")
	state := filepath.Join(p.options.StateDir, "state.json")
	require.NoError(t, os.Remove(state))
	require.NoError(t, os.Mkdir(state, 0o700))

	_, _, err := svc.PutObject(v1alpha1.KindBot, "fay", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"fay"},"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"home","template":{"lifetime":"Bot","resources":{"disk":"100Gi"}}}]}}`), Precondition{})

	require.ErrorIs(t, err, ErrNotKept)
	assert.Equal(t, "standard host-sandbox 2 4Gi 20Gi", said(homeOf(t, svc, "fay")))
}

// The host child takes a Bot whose templates name no class, while the place
// answers it naming one.
func TestTheHostChildIsAssignedTheNewForm(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", newTemplate, newPermissions)

	assignment, _ := svc.Assignment()

	require.NotEmpty(t, assignment.Bots)
	for _, assigned := range assignment.Bots {
		var bot struct {
			Spec struct {
				Workspaces []struct {
					Template map[string]any `json:"template"`
				} `json:"workspaces"`
			} `json:"spec"`
		}
		require.NoError(t, json.Unmarshal(assigned.Bot, &bot))
		require.NotEmpty(t, bot.Spec.Workspaces)
		assert.NotContains(t, bot.Spec.Workspaces[0].Template, "class", "%s", assigned.Bot)
		assert.Contains(t, bot.Spec.Workspaces[0].Template, "lifetime", "%s", assigned.Bot)
	}
	assert.Equal(t, "standard", answeredOf(t, svc, "fay").Spec.Workspaces[0].Template.Class)
}

// A service of the old form states no scope, which interface 1 no longer admits: its Bot stays, with
// its identity, over a restart too, and is not given a scope nobody named.
func TestABotWhoseServiceStatesNoScopeStays(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", `{"class":"standard","lifetime":"Bot"}`, unscopedPermissions)

	for _, again := range []string{"as written", "after a restart"} {
		require.Len(t, answeredOf(t, svc, "fay").Spec.Permissions.Services, 1, again)
		held := svc.(*service).objects["Bot/fay"].value.(*declaration.Bot)
		assert.Empty(t, held.Spec.Permissions.Services[0].Scope, again)
		svc = p.start(t)
	}
}

// A Bot kept by the release before stays, with its identity and generation, whatever characters its
// strings hold, over a write of what was answered and over what the daemon keeps itself.
func TestABotWhoseSoulHoldsControlCharactersStays(t *testing.T) {
	const soul = "a\u0080c\u0085d\u009fe\ufffff"
	const escaped = `a\u0080c\u0085d\u009fe\ufffff`
	p := newOldPlace(t)
	path := filepath.Join(p.dir, "state", "state.json")
	before := botUIDs(t, path)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var kept map[string]any
	require.NoError(t, json.Unmarshal(data, &kept))
	for _, o := range kept["objects"].([]any) {
		one := o.(map[string]any)
		source, err := base64.StdEncoding.DecodeString(one["source"].(string))
		require.NoError(t, err)
		if strings.Contains(string(source), `"name":"ada"`) {
			written := strings.Replace(string(source), `"role":"Helper"`, `"role":"Helper","soul":"`+escaped+`"`, 1)
			require.Contains(t, written, escaped)
			one["source"], one["generation"] = base64.StdEncoding.EncodeToString([]byte(written)), 7
		}
	}
	data, err = json.Marshal(kept)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	stays := func(svc Service, generation int64, when string) {
		t.Helper()
		o, ok := svc.(*service).objects["Bot/ada"]
		require.True(t, ok, when)
		assert.Equal(t, soul, o.value.(*declaration.Bot).Spec.Persona.Soul, when)
		assert.Equal(t, generation, o.value.GetGeneration(), when)
		assert.Equal(t, before, botUIDs(t, path), when)
	}

	svc := p.start(t)
	stays(svc, 7, "taken over")
	svc = p.start(t)
	stays(svc, 7, "after a restart")
	entry, err := svc.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	_, _, err = svc.PutObject(v1alpha1.KindBot, "ada", entry.Object, Precondition{})
	require.NoError(t, err)
	stays(svc, 7, "written as answered")

	// What the old form has no place for has the daemon write the source itself.
	whole := strings.Replace(newHome, "SOUL", escaped, 1)
	_, _, err = svc.PutObject(v1alpha1.KindBot, "ada", []byte(whole), Precondition{})
	require.NoError(t, err)
	svc = p.start(t)
	stays(svc, 8, "kept in the old form")
	unscoped := strings.Replace(whole, `,"scope":["repo"]`, "", 1)
	require.NotEqual(t, whole, unscoped)
	_, _, err = svc.PutObject(v1alpha1.KindBot, "ada", []byte(unscoped), Precondition{})
	require.NoError(t, err)
	stays(p.start(t), 8, "written with no scope")
}

const newHome = `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},` +
	`"spec":{"persona":{"role":"Helper","soul":"SOUL"},"agent":{"harness":"claude-code"},` +
	`"workspaces":[{"name":"home","template":` + newTemplate + `}],"permissions":` + newPermissions + `}}`

// What is answered of a service has no scope, so a client that writes back what it read keeps the one
// the place holds, over a restart too; another audience is another service.
func TestAWriteOfWhatWasAnsweredKeepsAServicesScope(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	putHome(t, svc, "fay", newTemplate, newPermissions)
	scope := func() []string {
		return svc.(*service).objects["Bot/fay"].value.(*declaration.Bot).Spec.Permissions.Services[0].Scope
	}
	entry, err := svc.Object(v1alpha1.KindBot, "fay")
	require.NoError(t, err)
	require.NotContains(t, string(entry.Object), "scope")
	_, _, err = svc.PutObject(v1alpha1.KindBot, "fay", entry.Object, Precondition{})
	require.NoError(t, err)

	assert.Equal(t, []string{"repo"}, scope())
	svc = p.start(t)
	assert.Equal(t, []string{"repo"}, scope())

	putHome(t, svc, "fay", newTemplate, strings.Replace(unscopedPermissions, `"audience":"codehub"`, `"audience":"other"`, 1))
	assert.Empty(t, scope())
}

const unscopedPermissions = `{"services":[{"name":"codehub","server":"https://codehub.example","audience":"codehub"}]}`

// The rest of the old form is taken as the release before took it: a Bot may name a pool, and a place
// may hold a BotPool.
func TestAPoolIsTakenAndAnswered(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	bot := `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"fay"},"spec":{"persona":{"role":"Helper"},` +
		`"agent":{"harness":"claude-code"},"pool":"team"}}`
	pool := `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"BotPool","metadata":{"name":"team"},"spec":{"maxBotsPerPod":5}}`
	_, _, err := svc.PutObject(v1alpha1.KindBot, "fay", []byte(bot), Precondition{})
	require.NoError(t, err)
	_, _, err = svc.PutObject(v1alpha1.KindBotPool, "team", []byte(pool), Precondition{})
	require.NoError(t, err)

	for range 2 {
		entry, err := svc.Object(v1alpha1.KindBot, "fay")
		require.NoError(t, err)
		assert.Contains(t, string(entry.Object), `"pool":"team"`)
		_, err = svc.Object(v1alpha1.KindBotPool, "team")
		require.NoError(t, err)
		svc = p.start(t)
	}
	assignment, _ := svc.Assignment()
	for _, assigned := range assignment.Bots {
		assert.NotContains(t, string(assigned.Bot), `"pool"`, "the host child is given the new form")
	}
}

// A Bot written with another class is a changed Bot, whose host child takes it anew.
func TestAnotherClassIsAnotherGeneration(t *testing.T) {
	p := newOldPlace(t)
	svc := p.start(t)
	generation := func() int64 { return svc.(*service).objects["Bot/fay"].value.GetGeneration() }
	putHome(t, svc, "fay", `{"class":"standard","lifetime":"Bot"}`, "")
	putHome(t, svc, "fay", `{"class":"standard","lifetime":"Bot"}`, "")
	require.Equal(t, int64(1), generation(), "control: the same Bot is not")

	putHome(t, svc, "fay", `{"class":"container","lifetime":"Bot"}`, "")

	assert.Equal(t, int64(2), generation())
}
