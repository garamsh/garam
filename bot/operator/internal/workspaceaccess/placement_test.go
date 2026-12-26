package workspaceaccess_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// only is the one workspace p holds.
func only(t *testing.T, p *provider) workspace.Workspace {
	t.Helper()
	all, err := p.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	return all[0]
}

func TestAcquire_RES1_GivesWhatTheBotAsksAndTheDefaultForTheRest(t *testing.T) {
	defaults := workspace.Resources{CPU: 1, MemoryBytes: 2 << 30, DiskBytes: 3 << 30}
	for name, test := range map[string]struct{ asked, want workspace.Resources }{
		"nothing asked": {want: defaults},
		"a CPU alone":   {asked: workspace.Resources{CPU: 4}, want: workspace.Resources{CPU: 4, MemoryBytes: 2 << 30, DiskBytes: 3 << 30}},
		"all of them": {
			asked: workspace.Resources{CPU: 4, MemoryBytes: 5 << 30, DiskBytes: 6 << 30},
			want:  workspace.Resources{CPU: 4, MemoryBytes: 5 << 30, DiskBytes: 6 << 30},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, options{defaults: defaults})

			answered := h.instance(h.botAsking(test.asked)).acquire()

			require.Equal(t, http.StatusOK, answered.status, answered.raw)
			assert.Equal(t, test.want, only(t, h.provider).Spec.Resources)
		})
	}
}

// A changed default disk is no other data volume to a workspace that exists: it keeps the one it has, and
// a new Bot's is given the new default.
func TestAcquire_AChangedDefaultDiskReachesNewWorkspacesAlone(t *testing.T) {
	const before, after = 2 << 30, 4 << 30
	h := newHarness(t, options{defaults: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: after}})
	p := h.instance(h.bot())
	current, data := heldBefore(t, h, p, func(s *workspace.Spec) { s.Resources.DiskBytes = before })

	answered := p.acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	ws, err := h.provider.Get(t.Context(), current.Name)
	require.NoError(t, err)
	assert.Equal(t, uint64(before), ws.Spec.Resources.DiskBytes)
	kept, err := h.provider.ReadFile(t.Context(), current.Name, workspace.DataPath+"/home.md")
	require.NoError(t, err)
	assert.Equal(t, data, kept)

	another := newHarness(t, options{defaults: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: after}})
	require.Equal(t, http.StatusOK, another.instance(another.bot()).acquire().status)
	assert.Equal(t, uint64(after), only(t, another.provider).Spec.Resources.DiskBytes, "a new workspace is given the new default")
}

func TestAcquire_AChangedProviderLeavesAWorkspaceWhereItIsAndMakesANewOneAtTheOther(t *testing.T) {
	beside := &provider{
		Provider: workspacefake.New(workspace.Capabilities{Labels: true}), failWith: map[string]error{}, calls: map[string]int{},
	}
	h := newHarness(t, options{beside: beside, madeAt: otherPlace})

	require.Equal(t, http.StatusOK, h.instance(h.bot()).acquire().status)
	made := only(t, beside)
	none, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, none, "a new workspace is made at the provider named")

	// The same Bot's workspace, held by the provider that was named before.
	require.NoError(t, beside.Delete(t.Context(), made.Name))
	_, _, err = h.provider.Provider.Create(t.Context(), made.Name, made.Spec)
	require.NoError(t, err)
	declared, _, err := h.namespaces.Bot(t.Context(), workspaceaccess.Bot{Namespace: watched, Name: mira})
	require.NoError(t, err)

	require.Equal(t, http.StatusOK, h.instance(declared).acquire().status)

	assert.Equal(t, made.Name, only(t, h.provider).Name)
	moved, err := beside.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, moved, "it is not made again, empty, at the other")
}

func TestAcquire_ServesNoWorkspaceToABotGaramDidNotDeclareAndLeavesTheOneItHas(t *testing.T) {
	h := newHarness(t, options{})
	declared := h.bot()
	p := h.instance(declared)
	require.Equal(t, http.StatusOK, p.acquire().status, "control: it is served while garam's marker is not asked")
	before := only(t, h.provider)
	declared.NotFromGaram = true
	h.namespaces.set(func(n *namespaces) { n.bots[workspaceaccess.Bot{Namespace: watched, Name: mira}] = declared })

	refused := p.acquire()

	assert.Equal(t, http.StatusUnprocessableEntity, refused.status, refused.raw)
	assert.Equal(t, access.CodeUnsupported, refused.code)
	assert.Equal(t, before, only(t, h.provider))
}
