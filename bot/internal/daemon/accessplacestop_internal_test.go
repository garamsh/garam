package daemon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func TestAccessServer_StartsAStoppedWorkspaceButNotOneItsPlaceStopped(t *testing.T) {
	s, place, provider := newTestAccess(t, &bytes.Buffer{})
	key := newKey(t)
	phase := func() access.Workspace {
		t.Helper()
		response := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var answered access.Workspace
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &answered))
		return answered
	}
	phase()
	all, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	name := all[0].Name

	// Control: a workspace its caller stopped is started again by the next acquire.
	_, err = provider.Stop(t.Context(), name, 0)
	require.NoError(t, err)
	assert.Equal(t, workspace.PhaseRunning, phase().Phase)

	// One its place stopped for its egress stays stopped, and the answer says why (LIFE-6, WS-1).
	_, err = provider.StopByPlace(name, workspace.StopEgressLimit, time.Now())
	require.NoError(t, err)
	answered := phase()
	assert.Equal(t, workspace.PhaseStopped, answered.Phase)
	assert.Equal(t, workspace.StopEgressLimit, answered.Reason)
	ws, err := provider.Provider.Get(t.Context(), name)
	require.NoError(t, err)
	assert.True(t, ws.Status.StoppedByPlace(), "the provider was not asked to start it")
}

// TestAcquire_StartsAPlaceStoppedWorkspaceOnAWordAfterTheStop holds that the Bot's word to start a
// workspace its place stopped starts it where the word came after the stop, and that a stop after the
// word stays (interface 1 START-1, WS-1).
func TestAcquire_StartsAPlaceStoppedWorkspaceOnAWordAfterTheStop(t *testing.T) {
	s, place, provider := newTestAccess(t, &bytes.Buffer{})
	key := newKey(t)
	phase := func() workspace.Phase {
		t.Helper()
		response := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var answered access.Workspace
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &answered))
		return answered.Phase
	}
	phase()
	all, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	name := all[0].Name
	stop := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	_, err = provider.StopByPlace(name, workspace.StopEgressLimit, stop)
	require.NoError(t, err)

	place.workspaceStart = stop.Add(-time.Minute)
	assert.Equal(t, workspace.PhaseStopped, phase(), "a word before the stop does not undo it")

	place.workspaceStart = stop.Add(time.Minute)
	assert.Equal(t, workspace.PhaseRunning, phase(), "a word after the stop starts it")

	_, err = provider.StopByPlace(name, workspace.StopEgressLimit, stop.Add(2*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, workspace.PhaseStopped, phase(), "a stop after the word stays")
}
