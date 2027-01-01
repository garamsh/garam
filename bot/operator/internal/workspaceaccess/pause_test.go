package workspaceaccess_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// stopWord has declared's Bot stopped by someone, or started again.
func (h *harness) stopWord(declared workspaceaccess.Declared, paused bool) {
	declared.Paused = paused
	h.namespaces.set(func(n *namespaces) {
		n.bots[workspaceaccess.Bot{Namespace: watched, Name: mira}] = declared
	})
}

// only is the one workspace the provider holds.
func (h *harness) only() workspace.Workspace {
	h.t.Helper()
	all, err := h.provider.List(h.t.Context())
	require.NoError(h.t, err)
	require.Len(h.t, all, 1)
	return all[0]
}

func acquired(t *testing.T, a answered) access.Workspace {
	t.Helper()
	require.Equal(t, http.StatusOK, a.status, a.raw)
	var answer access.Workspace
	require.NoError(t, json.Unmarshal([]byte(a.raw), &answer))
	return answer
}

// The workspace of a Bot someone stopped is stopped once its process is gone, and not before: the process ends the
// task in hand in it. Its data is kept, and the Bot started again has it back (interface 1 PAUSE-1).
func TestPause_StopsTheWorkspaceOnceTheProcessIsGoneKeepingItsData(t *testing.T) {
	h, held, p, host := hostingPlace(t)
	declared := h.namespaces.bots[host.Bot]
	workspaces := *p
	workspaces.credential = h.credential(watched, p.podName, p.pod.UID)
	require.Equal(t, workspace.PhaseRunning, acquired(t, workspaces.acquire()).Phase)
	data := []byte("the bot's home\n")
	require.NoError(t, h.provider.WriteFile(t.Context(), h.only().Name, workspace.DataPath+"/home.md", data))

	h.stopWord(declared, true)
	host.Paused = true
	held.set(host)
	held.becomes(t, mira, botv1.ReasonPaused)
	assert.Never(t, func() bool { return h.only().Status.Phase != workspace.PhaseRunning }, 300*time.Millisecond, every,
		"the process still ends its task in it")

	host.Exists = false
	held.set(host)
	require.Eventually(t, func() bool { return h.only().Status.Phase == workspace.PhaseStopped }, reporting, every)
	held.stays(t, mira, botv1.ReasonPaused)

	h.stopWord(declared, false)
	host.Paused, host.Exists = false, true
	held.set(host)
	assert.Equal(t, workspace.PhaseRunning, acquired(t, workspaces.acquire()).Phase, "a Bot started again has its workspace back")
	got, err := h.provider.ReadFile(t.Context(), h.only().Name, workspace.DataPath+"/home.md")
	require.NoError(t, err)
	assert.Equal(t, data, got, "its data is kept")
	assert.Never(t, func() bool { return h.only().Status.Phase != workspace.PhaseRunning }, 300*time.Millisecond, every)

	// The same Bot stopped a second time has its workspace stopped again.
	h.stopWord(declared, true)
	host.Paused, host.Exists = true, false
	held.set(host)
	require.Eventually(t, func() bool { return h.only().Status.Phase == workspace.PhaseStopped }, reporting, every)
}

// A program that asks for the workspace of a Bot someone stopped neither has one made nor started, and is told why.
func TestPause_AnAcquireMakesAndStartsNothing(t *testing.T) {
	h := newHarness(t, options{})
	declared := h.bot()
	p := h.instance(declared)
	h.stopWord(declared, true)
	answer := acquired(t, p.acquire())
	assert.Equal(t, workspace.PhaseStopped, answer.Phase)
	assert.Equal(t, access.ReasonPaused, answer.Reason)
	all, err := h.provider.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all, "none is made")

	h.stopWord(declared, false)
	require.Equal(t, workspace.PhaseRunning, acquired(t, p.acquire()).Phase, "control: of a Bot nobody stopped one is made")
	h.stopWord(declared, true)
	assert.Equal(t, workspace.PhaseRunning, acquired(t, p.acquire()).Phase, "one that runs is answered as it is")
	_, err = h.provider.Stop(t.Context(), h.only().Name, 0)
	require.NoError(t, err)
	answer = acquired(t, p.acquire())
	assert.Equal(t, workspace.PhaseStopped, answer.Phase)
	assert.Equal(t, access.ReasonPaused, answer.Reason)
	assert.Equal(t, workspace.PhaseStopped, h.only().Status.Phase, "none is started")

	_, err = h.provider.StopByPlace(h.only().Name, workspace.StopEgressLimit, time.Now())
	require.NoError(t, err)
	assert.Equal(t, workspace.StopEgressLimit, acquired(t, p.acquire()).Reason, "a stop of the place's own keeps its reason")
}

// A connector that starts while a Bot is stopped starts nothing of it, and stops what still runs.
func TestPause_ARestartedConnectorStartsNothing(t *testing.T) {
	before := newHarness(t, options{})
	declared := before.bot()
	require.Equal(t, workspace.PhaseRunning, acquired(t, before.instance(declared).acquire()).Phase)
	before.stopWord(declared, true)

	held := newHosts()
	h := newHarness(t, options{after: before, hosts: held, provider: before.provider})
	held.set(workspaceaccess.Host{
		Bot: workspaceaccess.Bot{Namespace: watched, Name: mira}, UID: declared.UID, Generation: 3, Paused: true,
	})
	held.becomes(t, mira, botv1.ReasonPaused)
	require.Eventually(t, func() bool { return h.only().Status.Phase == workspace.PhaseStopped }, reporting, every)
	assert.Never(t, func() bool { return h.only().Status.Phase != workspace.PhaseStopped }, 300*time.Millisecond, every)
}

// A Bot that nothing ever ran says that it is stopped, and one started again says so until its process comes.
func TestPause_ABotWithNoProcessSaysItIsStoppedAndNotThatItFailed(t *testing.T) {
	_, held, _, host := hostingPlace(t)
	host.Exists, host.Paused = false, true
	held.set(host)
	held.becomes(t, mira, botv1.ReasonPaused)
	held.stays(t, mira, botv1.ReasonPaused)

	host.Exists, host.Container, host.Ended = true, "", workspaceaccess.Ended{Reason: "Failed", Message: "killed"}
	held.set(host)
	held.stays(t, mira, botv1.ReasonPaused)
}
