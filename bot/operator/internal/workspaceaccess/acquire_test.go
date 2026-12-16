package workspaceaccess_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/certificate"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

func TestAcquire_AnswersAProvidersErrorAsInterface7MapsIt(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   access.Code
		retry  bool
	}{
		{"ErrInvalid", fmt.Errorf("%w: the class's memory", workspace.ErrInvalid), http.StatusUnprocessableEntity, access.CodeUnsupported, false},
		{"ErrUnsupported", fmt.Errorf("%w: egress", workspace.ErrUnsupported), http.StatusUnprocessableEntity, access.CodeUnsupported, false},
		{"ErrConflict", fmt.Errorf("%w: the name", workspace.ErrConflict), http.StatusServiceUnavailable, access.CodeTemporarilyUnavailable, false},
		{"ErrDeleting", fmt.Errorf("%w: the earlier incarnation", workspace.ErrDeleting), http.StatusConflict, access.CodeDeleting, true},
		{"any other failure", errors.New("the API server is down at 10.0.0.1"), http.StatusServiceUnavailable, access.CodeTemporarilyUnavailable, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, options{})
			p := h.instance(h.bot())
			h.provider.set(func(p *provider) { p.failWith["Create"] = tt.err })

			refused := p.acquire()

			assert.Equal(t, tt.status, refused.status, refused.raw)
			assert.Equal(t, tt.code, refused.code)
			assert.Equal(t, tt.retry, refused.header.Get(access.HeaderRetryAfter) != "", "Retry-After")
			if tt.status >= 500 {
				assert.NotContains(t, refused.raw, "10.0.0.1", "a 5xx names nothing of the server's own failure")
			}
			// Control: the same call is answered once the provider answers.
			h.provider.set(func(p *provider) { delete(p.failWith, "Create") })
			assert.Equal(t, http.StatusOK, p.acquire().status)
		})
	}
}

func TestWorkspace_AnswersTheModelsTrustItsPlaceGivesWhereCheckTrustTakesIt(t *testing.T) {
	h := newHarness(t, options{})
	p := h.instance(h.bot())
	root, err := certificate.Issue("gateway", []string{"gateway.invalid"}, time.Now(), time.Hour)
	require.NoError(t, err)
	trust := string(certificate.Bundle(root))
	modelOf := func(a answered) access.Model {
		t.Helper()
		require.Equal(t, http.StatusOK, a.status, a.raw)
		var space access.Workspace
		require.NoError(t, json.Unmarshal([]byte(a.raw), &space))
		return space.Model
	}
	setTrust := func(value string) {
		h.issuer.mu.Lock()
		defer h.issuer.mu.Unlock()
		h.issuer.trust = value
	}

	assert.Empty(t, modelOf(p.acquire()).Trust, "a place whose gateway the system roots verify answers no trust")
	setTrust(trust)
	assert.Equal(t, trust, modelOf(p.acquire()).Trust, "an acquire answers the place's trust")
	assert.Equal(t, trust, modelOf(p.call(http.MethodGet, mainPath, nil)).Trust, "a read answers it too")

	setTrust("not a root")
	refused := p.call(http.MethodGet, mainPath, nil)
	assert.Equal(t, http.StatusServiceUnavailable, refused.status, "a trust TRUST-1 does not take")
	assert.Equal(t, access.CodeTemporarilyUnavailable, refused.code)
	assert.NotContains(t, refused.raw, "not a root")
}

func TestAcquire_StartsAStoppedWorkspaceButNotOneItsPlaceStopped(t *testing.T) {
	h := newHarness(t, options{})
	p := h.instance(h.bot())
	require.Equal(t, http.StatusOK, p.acquire().status)
	all, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	name := all[0].Name

	// Control: a workspace its caller stopped is started again by the next acquire.
	_, err = h.provider.Stop(t.Context(), name, 0)
	require.NoError(t, err)
	assert.Equal(t, workspace.PhaseRunning, acquiredPhase(t, p.acquire()))

	// One its place stopped for its egress stays stopped, and the answer says why (LIFE-6, WS-1).
	_, err = h.provider.StopByPlace(name, workspace.StopEgressLimit, time.Now())
	require.NoError(t, err)
	a := p.acquire()
	require.Equal(t, http.StatusOK, a.status, a.raw)
	var answered access.Workspace
	require.NoError(t, json.Unmarshal([]byte(a.raw), &answered))
	assert.Equal(t, workspace.PhaseStopped, answered.Phase)
	assert.Equal(t, workspace.StopEgressLimit, answered.Reason)
	ws, err := h.provider.Get(t.Context(), name)
	require.NoError(t, err)
	assert.True(t, ws.Status.StoppedByPlace(), "the provider was not asked to start it")
}

// TestAcquire_StartsAPlaceStoppedWorkspaceOnceOnAWordAfterTheStop holds that the Bot's word to start a
// workspace its place stopped starts it where the word came after the stop, and that a stop after the
// word stays (interface 1 START-1, WS-1).
func TestAcquire_StartsAPlaceStoppedWorkspaceOnceOnAWordAfterTheStop(t *testing.T) {
	h := newHarness(t, options{})
	declared := h.bot()
	p := h.instance(declared)
	require.Equal(t, http.StatusOK, p.acquire().status)
	all, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	name := all[0].Name
	word := func(at time.Time) {
		declared.WorkspaceStart = at
		h.namespaces.mu.Lock()
		h.namespaces.bots[workspaceaccess.Bot{Namespace: watched, Name: mira}] = declared
		h.namespaces.mu.Unlock()
	}
	stop := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	_, err = h.provider.StopByPlace(name, workspace.StopEgressLimit, stop)
	require.NoError(t, err)

	word(stop.Add(-time.Minute))
	assert.Equal(t, workspace.PhaseStopped, acquiredPhase(t, p.acquire()), "a word before the stop does not undo it")

	word(stop.Add(time.Minute))
	assert.Equal(t, workspace.PhaseRunning, acquiredPhase(t, p.acquire()), "a word after the stop starts it")

	_, err = h.provider.StopByPlace(name, workspace.StopEgressLimit, stop.Add(2*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, workspace.PhaseStopped, acquiredPhase(t, p.acquire()), "a stop after the word stays")
}

// acquiredPhase is the phase an acquire's answer gives.
func acquiredPhase(t *testing.T, a answered) workspace.Phase {
	t.Helper()
	require.Equal(t, http.StatusOK, a.status, a.raw)
	var answered access.Workspace
	require.NoError(t, json.Unmarshal([]byte(a.raw), &answered))
	return answered.Phase
}

// heldBefore remakes the workspace p's first acquire made under the spec change makes of it, as a
// release of the connector before an upgrade made it, with a file on its data volume.
func heldBefore(t *testing.T, h *harness, p *process, change func(*workspace.Spec)) (workspace.Workspace, []byte) {
	t.Helper()
	require.Equal(t, http.StatusOK, p.acquire().status)
	all, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	current := all[0]
	require.NoError(t, h.provider.Delete(t.Context(), current.Name))
	before := current.Spec
	before.Env = nil
	change(&before)
	_, _, err = h.provider.Create(t.Context(), current.Name, before)
	require.NoError(t, err)
	data := []byte("the bot's home\n")
	require.NoError(t, h.provider.WriteFile(t.Context(), current.Name, workspace.DataPath+"/home.md", data))
	return current, data
}

// An upgrade of the connector to another harness image moves each workspace to it on the next acquire,
// with its data kept (garamsh/garam#2267, interface 3 LIFE-7).
func TestAcquire_MovesAWorkspaceOfAnEarlierImageToTheCurrentOneKeepingItsData(t *testing.T) {
	h := newHarness(t, options{})
	p := h.instance(h.bot())
	current, data := heldBefore(t, h, p, func(s *workspace.Spec) {
		s.Image = "registry.example/claude-code@sha256:" + strings.Repeat("0", 64)
	})

	assert.Equal(t, http.StatusOK, p.acquire().status, "the workspace is acquired, not refused as another spec")

	ws, err := h.provider.Get(t.Context(), current.Name)
	require.NoError(t, err)
	assert.Equal(t, current.Spec.Image, ws.Spec.Image, "the workspace runs the connector's image")
	assert.Equal(t, workspace.PhaseRunning, ws.Status.Phase)
	got, err := h.provider.ReadFile(t.Context(), current.Name, workspace.DataPath+"/home.md")
	require.NoError(t, err)
	assert.Equal(t, data, got, "its data is kept")
}

// A class that asks another data volume than the workspace holds is refused, naming the difference, and
// the data is not deleted to make it.
func TestAcquire_RefusesAnotherDataVolumeAsUnsupportedNamingIt(t *testing.T) {
	h := newHarness(t, options{})
	p := h.instance(h.bot())
	current, data := heldBefore(t, h, p, func(s *workspace.Spec) { s.Resources.DiskBytes *= 2 })

	refused := p.acquire()

	assert.Equal(t, http.StatusUnprocessableEntity, refused.status, refused.raw)
	assert.Equal(t, access.CodeUnsupported, refused.code)
	assert.Contains(t, refused.raw, "data volume", "the refusal says why")
	got, err := h.provider.ReadFile(t.Context(), current.Name, workspace.DataPath+"/home.md")
	require.NoError(t, err)
	assert.Equal(t, data, got, "its data is kept")
}

// A class whose disk grew reaches the workspace where the place's provider grows a data volume in
// place: the acquire is answered, the workspace holds the larger disk, and its data is kept (interface 3
// LIFE-8, garamsh/garam#2935). A provider that grows none is refused as another data volume.
func TestAcquire_GrowsTheDataVolumeWhereTheProviderCanKeepingItsData(t *testing.T) {
	for _, grows := range []bool{true, false} {
		t.Run(map[bool]string{true: "grows", false: "grows none"}[grows], func(t *testing.T) {
			h := newHarness(t, options{growDisk: grows})
			p := h.instance(h.bot())
			current, data := heldBefore(t, h, p, func(s *workspace.Spec) { s.Resources.DiskBytes /= 2 })

			answered := p.acquire()

			ws, err := h.provider.Get(t.Context(), current.Name)
			require.NoError(t, err)
			if grows {
				assert.Equal(t, http.StatusOK, answered.status, answered.raw)
				assert.Equal(t, current.Spec.Resources.DiskBytes, ws.Spec.Resources.DiskBytes, "the workspace holds the class's disk")
			} else {
				assert.Equal(t, http.StatusUnprocessableEntity, answered.status, answered.raw)
				assert.Contains(t, answered.raw, "does not grow in place", "the refusal says why")
			}
			got, err := h.provider.ReadFile(t.Context(), current.Name, workspace.DataPath+"/home.md")
			require.NoError(t, err)
			assert.Equal(t, data, got, "its data is kept")
		})
	}
}

// TestAcquire_AnswersAnUnreachedPlacesWorkspaceUnknownWhileThePodPlaceAcquires holds that a workspace of
// a place whose provider cannot reach its backend is answered, not refused: unknown, with the provider's
// reason and wait, on an acquire and on a read, while the Pod place beside it acquires (#2981).
func TestAcquire_AnswersAnUnreachedPlacesWorkspaceUnknownWhileThePodPlaceAcquires(t *testing.T) {
	unreached := workspaceaccess.UnreachedError{Reason: "the place cannot reach its mvmd fleet now", Wait: 7 * time.Second}
	h := newHarness(t, options{unreached: unreached})
	declared := h.bot()
	declared.Attachments["box"] = workspaceaccess.Attachment{Class: "machine"}
	p := h.instance(declared)
	box := access.WorkspacesPath + "box"

	for _, method := range []string{http.MethodPut, http.MethodGet} {
		a := p.call(method, box, nil)
		require.Equal(t, http.StatusOK, a.status, "%s: %s", method, a.raw)
		var answered access.Workspace
		require.NoError(t, json.Unmarshal([]byte(a.raw), &answered))
		assert.Equal(t, workspace.PhaseUnknown, answered.Phase, method)
		assert.Equal(t, unreached.Reason, answered.Reason, method)
		assert.Equal(t, "7", a.header.Get(access.HeaderRetryAfter), method)
	}
	// Control: the Pod place's workspace of the same Bot is acquired.
	assert.Equal(t, workspace.PhaseRunning, acquiredPhase(t, p.acquire()))
}
