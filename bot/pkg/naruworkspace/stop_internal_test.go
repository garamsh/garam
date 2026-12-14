package naruworkspace

import (
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// stopProvider holds one running Machine, box, and keeps the warnings it raises.
func stopProvider(t *testing.T) (*Provider, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var warned []string
	p := &Provider{
		cfg: Config{Warn: func(m string) {
			mu.Lock()
			defer mu.Unlock()
			warned = append(warned, m)
		}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))},
		record: map[v1alpha1.Name]*entry{"box": {id: "m-1", status: machineapi.Status{Phase: machineapi.PhaseRunning}}},
	}
	return p, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), warned...)
	}
}

func statusEvent(status machineapi.Status) machineapi.EventPage {
	return machineapi.EventPage{Events: []machineapi.Event{{Type: machineapi.EventStatus, Machine: "box", ID: "m-1", Status: status}}}
}

func TestApply_ReportsAStopByTheHostAndWarnsOnce(t *testing.T) {
	p, warnings := stopProvider(t)
	stopped := machineapi.Status{
		Phase: machineapi.PhaseStopped, StopReason: machineapi.StopEgressLimit,
		Reason: "more new connections than the host allows in its window",
	}

	p.apply(t.Context(), statusEvent(stopped))

	ws, err := p.Get(t.Context(), "box")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhaseStopped, Reason: v1alpha1.StopEgressLimit}, ws.Status)
	assert.True(t, ws.Status.StoppedByPlace())
	require.Len(t, warnings(), 1)
	assert.Contains(t, warnings()[0], "egress-limit")
	assert.Contains(t, warnings()[0], "more new connections")

	// The same stop read again is not told again.
	p.apply(t.Context(), statusEvent(stopped))
	assert.Len(t, warnings(), 1)
}

func TestApply_AStopByTheCallerHasNoReason(t *testing.T) {
	p, warnings := stopProvider(t)

	p.apply(t.Context(), statusEvent(machineapi.Status{Phase: machineapi.PhaseStopped}))

	ws, err := p.Get(t.Context(), "box")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhaseStopped}, ws.Status)
	assert.False(t, ws.Status.StoppedByPlace())
	assert.Empty(t, warnings())
}
