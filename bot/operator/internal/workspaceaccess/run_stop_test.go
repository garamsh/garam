package workspaceaccess_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// Every process of a run ends with its workspace, whose data is kept, and the Bot's process has it back as it next
// acquires it.
func TestStopWorkspaces_StopsThoseOfTheBotAlone(t *testing.T) {
	always := func() bool { return true }
	h, _, p, host := hostingPlace(t)
	workspaces := *p
	workspaces.credential = h.credential(watched, p.podName, p.pod.UID)
	require.Equal(t, workspace.PhaseRunning, acquired(t, workspaces.acquire()).Phase)
	data := []byte("the bot's home\n")
	require.NoError(t, h.provider.WriteFile(t.Context(), h.only().Name, workspace.DataPath+"/home.md", data))

	require.NoError(t, h.service.StopWorkspaces(t.Context(), host.Bot, "another-uid", always))
	require.NoError(t, h.service.StopWorkspaces(t.Context(), workspaceaccess.Bot{Namespace: watched, Name: "other"}, host.UID, always))
	require.NoError(t, h.service.StopWorkspaces(t.Context(), host.Bot, host.UID, func() bool { return false }), "a run its Bot ended meanwhile")
	assert.Equal(t, workspace.PhaseRunning, h.only().Status.Phase)

	require.NoError(t, h.service.StopWorkspaces(t.Context(), host.Bot, host.UID, always))
	assert.Contains(t, []workspace.Phase{workspace.PhaseStopping, workspace.PhaseStopped}, h.only().Status.Phase)
	require.Eventually(t, func() bool { return h.only().Status.Phase == workspace.PhaseStopped }, reporting, every)
	require.NoError(t, h.service.StopWorkspaces(t.Context(), host.Bot, host.UID, always), "what is stopped stays so")

	assert.Equal(t, workspace.PhaseRunning, acquired(t, workspaces.acquire()).Phase)
	got, err := h.provider.ReadFile(t.Context(), h.only().Name, workspace.DataPath+"/home.md")
	require.NoError(t, err)
	assert.Equal(t, data, got)
}
