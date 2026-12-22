package workspaceaccess

import (
	"context"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

const nodePluginRef = "ghcr.io/garamsh/plugins/node@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// fakeMvmd is mvmd as a Sandbox's annotations show it: the list the caller writes, the states its node
// agent writes back, and the restarts it makes, one for each new word.
type fakeMvmd struct {
	mu       sync.Mutex
	lists    map[workspace.Name][]sandboxworkspace.Plugin
	states   map[workspace.Name][]sandboxworkspace.PluginState
	asked    map[workspace.Name]string
	observed map[workspace.Name]string
	restarts map[workspace.Name]int
}

func newFakeMvmd() *fakeMvmd {
	return &fakeMvmd{
		lists: map[workspace.Name][]sandboxworkspace.Plugin{}, states: map[workspace.Name][]sandboxworkspace.PluginState{},
		asked: map[workspace.Name]string{}, observed: map[workspace.Name]string{}, restarts: map[workspace.Name]int{},
	}
}

func (m *fakeMvmd) SetPlugins(_ context.Context, name workspace.Name, plugins []sandboxworkspace.Plugin) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if held, ok := m.lists[name]; ok && slices.EqualFunc(held, plugins, func(a, b sandboxworkspace.Plugin) bool {
		return a.Name == b.Name && a.Ref == b.Ref && a.Enabled == b.Enabled && maps.Equal(a.Options, b.Options)
	}) {
		return nil // the same list is not written again, so the node agent's states stand
	}
	m.lists[name] = plugins
	// The node agent applies a plugin of tools at once.
	states := []sandboxworkspace.PluginState{}
	for _, p := range plugins {
		state := "Disabled"
		if p.Enabled {
			state = "Applied"
		}
		states = append(states, sandboxworkspace.PluginState{Name: p.Name, Digest: "sha256:01", State: state})
	}
	m.states[name] = states
	return nil
}

func (m *fakeMvmd) Plugins(_ context.Context, name workspace.Name) (sandboxworkspace.Plugins, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return sandboxworkspace.Plugins{
		Wanted: m.lists[name], Known: m.lists[name] != nil, States: m.states[name],
		RestartRequested: m.asked[name], RestartObserved: m.observed[name],
	}, nil
}

func (m *fakeMvmd) RequestRestart(_ context.Context, name workspace.Name, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked[name] == value {
		return nil
	}
	m.asked[name] = value
	// The node agent restarts the workspace once for the word, and the plugin that waited is applied.
	m.restarts[name]++
	m.observed[name] = value
	for i := range m.states[name] {
		if m.states[name][i].State == "RestartRequired" {
			m.states[name][i].State = "Applied"
		}
	}
	return nil
}

func (m *fakeMvmd) AdoptRestart(_ context.Context, name workspace.Name, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asked[name] == "" && m.observed[name] == "" {
		m.asked[name], m.observed[name] = value, value
	}
	return nil
}

// needsRestart has the node agent answer every plugin of the workspace as waiting for a restart.
func (m *fakeMvmd) needsRestart(name workspace.Name) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.states[name] {
		m.states[name][i].State = "RestartRequired"
		m.states[name][i].Reason = "NestedVirtualization"
	}
}

func (m *fakeMvmd) read(name workspace.Name) ([]sandboxworkspace.Plugin, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lists[name], m.restarts[name]
}

// pluginBots declares one Bot, and records what is written to its status.
type pluginBots struct {
	mu       sync.Mutex
	declared Declared
	written  []PluginReport
}

func (b *pluginBots) Served(context.Context, string) (bool, error) { return true, nil }
func (b *pluginBots) Bot(_ context.Context, bot Bot) (Declared, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if bot != mira {
		return Declared{}, false, nil
	}
	return b.declared, true, nil
}
func (b *pluginBots) Class(context.Context, string, string) (Class, bool, error) {
	return Class{}, false, nil
}
func (b *pluginBots) UID(context.Context, Bot) (string, bool, error) {
	return b.declared.UID, true, nil
}
func (b *pluginBots) WritePlugins(_ context.Context, bot Bot, uid string, report PluginReport) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if bot == mira && uid == b.declared.UID {
		b.written = append(b.written, report)
	}
	return nil
}

func (b *pluginBots) set(change func(*Declared)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change(&b.declared)
}

func (b *pluginBots) last(t *testing.T) PluginReport {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	require.NotEmpty(t, b.written, "nothing was written to the Bot's status")
	return b.written[len(b.written)-1]
}

type pluginHarness struct {
	service *service
	bots    *pluginBots
	mvmd    *fakeMvmd
	name    workspace.Name
}

func newPluginHarness(t *testing.T, plugins ...botv1.Plugin) *pluginHarness {
	t.Helper()
	return newBoundPluginHarness(t, nil, plugins...)
}

// newBoundPluginHarness is a harness whose workspace is made holding bindings.
func newBoundPluginHarness(t *testing.T, bindings []workspace.SecretBinding, plugins ...botv1.Plugin) *pluginHarness {
	t.Helper()
	h := &pluginHarness{
		bots: &pluginBots{declared: Declared{UID: "mira-uid", Plugins: plugins}},
		mvmd: newFakeMvmd(),
	}
	provider := workspacefake.New(workspace.Capabilities{Labels: true, SecretBindings: true})
	built, err := NewService(Config{
		Release: sweepRelease, Namespaces: []string{team}, Origins: []string{"https://garam.invalid"},
		Keys: noKeys{}, Pods: pods{}, Bots: h.bots, LiveBots: h.bots, PluginStatus: h.bots,
		Places: map[string]Place{sandboxworkspace.Name: {Provider: provider, Plugins: h.mvmd}},
	})
	require.NoError(t, err)
	h.service = built.(*service)
	h.name = workspaceName(sweepRelease, mira, "mira-uid", "main")
	_, _, err = provider.Create(context.Background(), h.name, workspace.Spec{
		Image:     "registry.invalid/agent@sha256:0000000000000000000000000000000000000000000000000000000000000000",
		Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}, Ports: []uint16{7700},
		Labels: labelsOf(sweepRelease, mira, "mira-uid", "main"), SecretBindings: bindings,
	})
	require.NoError(t, err)
	return h
}

func (h *pluginHarness) pass() { h.service.syncPlugins(context.Background()) }

func TestSyncPlugins_PLUG1_TurningAPluginOnGivesMvmdTheListAndItsStateReachesTheBot(t *testing.T) {
	node := botv1.Plugin{Name: pluginNode, Ref: nodePluginRef, Version: "1.2.0", Options: map[string]string{"version": "lts"}}
	h := newPluginHarness(t, node)
	h.pass()
	list, _ := h.mvmd.read(h.name)
	require.Len(t, list, 1)
	assert.False(t, list[0].Enabled, "a plugin that is off is in the list, off")
	assert.Equal(t, botv1.PluginDisabled, h.bots.last(t).Plugins[0].State)

	node.Enabled = true
	h.bots.set(func(d *Declared) { d.Plugins = []botv1.Plugin{node} })
	h.pass()

	list, _ = h.mvmd.read(h.name)
	require.Len(t, list, 1)
	assert.Equal(t, sandboxworkspace.Plugin{Name: pluginNode, Ref: nodePluginRef, Options: map[string]string{"version": "lts"}, Enabled: true}, list[0])
	report := h.bots.last(t)
	require.Len(t, report.Plugins, 1)
	assert.Equal(t, botv1.PluginStatus{Attachment: "main", Name: pluginNode, Digest: "sha256:01", State: botv1.PluginApplied}, report.Plugins[0])

	// Leaving it out takes it off: the list is written empty, never left as it was.
	h.bots.set(func(d *Declared) { d.Plugins = nil })
	h.pass()
	list, _ = h.mvmd.read(h.name)
	assert.NotNil(t, list)
	assert.Empty(t, list)
}

func TestSyncPlugins_PLUG3_AWorkspaceThatNeedsARestartIsNotRestartedUntilItIsAskedFor(t *testing.T) {
	android := botv1.Plugin{Name: "android", Ref: nodePluginRef, Version: "1", Enabled: true}
	h := newPluginHarness(t, android)
	h.pass()
	h.mvmd.needsRestart(h.name)

	for range 3 {
		h.pass()
	}
	_, restarts := h.mvmd.read(h.name)
	assert.Zero(t, restarts, "the place restarted a workspace nobody asked to restart")
	report := h.bots.last(t)
	assert.Equal(t, botv1.PluginRestartRequired, report.Plugins[0].State)
	assert.True(t, report.RestartObserved.IsZero())

	asked := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	h.bots.set(func(d *Declared) { d.WorkspaceRestart = asked })
	h.pass()
	h.pass()

	_, restarts = h.mvmd.read(h.name)
	assert.Equal(t, 1, restarts, "one word restarts once")
	report = h.bots.last(t)
	assert.Equal(t, asked, report.RestartObserved)
	assert.Equal(t, botv1.PluginApplied, report.Plugins[0].State)
}

func TestSyncPlugins_APlaceWithoutPluginsIsGivenNone(t *testing.T) {
	h := newPluginHarness(t, botv1.Plugin{Name: pluginNode, Ref: nodePluginRef, Version: "1", Enabled: true})
	place := h.service.cfg.Places[sandboxworkspace.Name]
	place.Plugins = nil
	h.service.cfg.Places[sandboxworkspace.Name] = place

	h.pass()
	list, _ := h.mvmd.read(h.name)
	assert.Nil(t, list)
	assert.Empty(t, h.bots.written)
}

func TestSyncPlugins_APlaceThatDoesNotAnnouncePluginsIsGivenNone(t *testing.T) {
	h := newPluginHarness(t, botv1.Plugin{Name: pluginNode, Ref: nodePluginRef, Version: "1", Enabled: true})
	place := h.service.cfg.Places[sandboxworkspace.Name]
	place.Announced = func(capability string) bool { return capability != capabilityPlugins }
	h.service.cfg.Places[sandboxworkspace.Name] = place

	h.pass()
	list, _ := h.mvmd.read(h.name)
	assert.Nil(t, list)
	assert.Empty(t, h.bots.written)

	place.Announced = func(string) bool { return true }
	h.service.cfg.Places[sandboxworkspace.Name] = place
	h.pass()
	list, _ = h.mvmd.read(h.name)
	assert.Len(t, list, 1, "an announced capability leaves the behavior as it was")
}

func TestGivePlugins_AWorkspaceJustMadeIsNotRestartedForAWordAskedBeforeItExisted(t *testing.T) {
	h := newPluginHarness(t)
	asked := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	declared := Declared{UID: h.bots.declared.UID, WorkspaceRestart: asked}
	target := target{name: h.name, place: Place{Plugins: h.mvmd}}

	require.NoError(t, h.service.givePlugins(context.Background(), target, declared, true))
	require.NoError(t, h.service.givePlugins(context.Background(), target, declared, false))
	_, restarts := h.mvmd.read(h.name)
	assert.Zero(t, restarts, "a new workspace was restarted for an old word")

	declared.WorkspaceRestart = asked.Add(time.Hour)
	require.NoError(t, h.service.givePlugins(context.Background(), target, declared, false))
	_, restarts = h.mvmd.read(h.name)
	assert.Equal(t, 1, restarts, "a later word still restarts it")
}

// The services and the stand-in the place answers for the first.
const (
	codehubService = "codehub"
	wikiService    = "wiki"
	codehubStandIn = "{sandbox-route:codehub}"
)

// unreadableRoutes is a service issuer of a place that may not list its routes.
type unreadableRoutes struct{}

func (unreadableRoutes) ServiceRoutes(context.Context, []string) ([]workspace.SecretBinding, error) {
	return nil, ErrServicesUnreadable
}

func TestSyncPlugins_STA3_TheBotsServicesConditionSaysWhichServiceHasNoBindingAndWhy(t *testing.T) {
	bound := []workspace.SecretBinding{{Placeholder: codehubStandIn, Secret: codehubService}}
	for name, test := range map[string]struct {
		bindings []workspace.SecretBinding
		issuer   ServiceIssuer
		services []string
		want     *ServicesReport
	}{
		"each service is bound": {bindings: bound, services: []string{codehubService}, want: &ServicesReport{}},
		"one has no binding and the place lists its routes": {
			bindings: bound, services: []string{wikiService, codehubService},
			want: &ServicesReport{Unavailable: []string{wikiService}, Reason: botv1.ReasonNoRoute},
		},
		"the place may not list its routes": {
			issuer: unreadableRoutes{}, services: []string{codehubService},
			want: &ServicesReport{Unavailable: []string{codehubService}, Reason: botv1.ReasonRoutesUnreadable},
		},
		"a Bot that declares none has no condition": {bindings: bound, want: nil},
	} {
		t.Run(name, func(t *testing.T) {
			h := newBoundPluginHarness(t, test.bindings)
			h.bots.set(func(d *Declared) { d.Services = test.services })
			place := h.service.cfg.Places[sandboxworkspace.Name]
			place.Services = test.issuer
			h.service.cfg.Places[sandboxworkspace.Name] = place

			h.pass()

			assert.Equal(t, test.want, h.bots.last(t).Services)
		})
	}
}
