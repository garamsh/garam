package naruworkspace

import (
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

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
		}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return learnedAt }},
		record: map[v1alpha1.Name]*entry{"box": {id: "m-1", status: machineapi.Status{Phase: machineapi.PhaseRunning}}},
	}
	return p, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), warned...)
	}
}

// learnedAt is the stop provider's clock, later than every event's time.
var learnedAt = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func statusEvent(status machineapi.Status, at time.Time) machineapi.EventPage {
	return machineapi.EventPage{Events: []machineapi.Event{{Type: machineapi.EventStatus, Machine: "box", ID: "m-1", Status: status, Time: at}}}
}

func TestApply_ReportsAStopByTheHostAndWarnsOnce(t *testing.T) {
	p, warnings := stopProvider(t)
	stopped := machineapi.Status{
		Phase: machineapi.PhaseStopped, StopReason: machineapi.StopEgressLimit,
		Reason: "more new connections than the host allows in its window",
	}

	at := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	p.apply(t.Context(), statusEvent(stopped, at))

	ws, err := p.Get(t.Context(), "box")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhaseStopped, Reason: v1alpha1.StopEgressLimit, StoppedAt: at}, ws.Status)
	assert.True(t, ws.Status.StoppedByPlace())
	require.Len(t, warnings(), 1)
	assert.Contains(t, warnings()[0], "egress-limit")
	assert.Contains(t, warnings()[0], "more new connections")

	// The same stop read again is not told again, and keeps the time of the event that first carried it.
	p.apply(t.Context(), statusEvent(stopped, at.Add(time.Minute)))
	assert.Len(t, warnings(), 1)
	ws, err = p.Get(t.Context(), "box")
	require.NoError(t, err)
	assert.Equal(t, at, ws.Status.StoppedAt)
}

// TestApply_AStopAfterAStartIsTimedAnew holds that a stop by the host after the Machine was started
// again is answered with its own time, so a word given between the two stops does not undo the second
// (LIFE-6).
func TestApply_AStopAfterAStartIsTimedAnew(t *testing.T) {
	p, _ := stopProvider(t)
	first := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	second := first.Add(time.Hour)

	p.apply(t.Context(), statusEvent(machineapi.Status{Phase: machineapi.PhaseStopped, StopReason: machineapi.StopEgressLimit, Generation: 1}, first))
	p.apply(t.Context(), statusEvent(machineapi.Status{Phase: machineapi.PhaseRunning, Generation: 2}, first.Add(time.Minute)))
	p.apply(t.Context(), statusEvent(machineapi.Status{Phase: machineapi.PhaseStopped, StopReason: machineapi.StopEgressLimit, Generation: 2}, second))

	ws, err := p.Get(t.Context(), "box")
	require.NoError(t, err)
	assert.Equal(t, second, ws.Status.StoppedAt)
}

// TestStoppedAt_AStopLearnedFromAReadIsTimedWhenLearned holds that a stop the provider learns of from a
// list or a read, which carry no time, is answered with the time it learned it, and that one it already
// held keeps its own.
func TestStoppedAt_AStopLearnedFromAReadIsTimedWhenLearned(t *testing.T) {
	stopped := machineapi.Status{Phase: machineapi.PhaseStopped, StopReason: machineapi.StopEgressLimit, Generation: 3}
	m := machineapi.Machine{ID: "m-1", Name: "box", Status: stopped}
	held := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)

	assert.Equal(t, learnedAt, entryOf(nil, m, learnedAt).stoppedAt)
	assert.Equal(t, held, entryOf(&entry{id: "m-1", status: stopped, stoppedAt: held}, m, learnedAt).stoppedAt)
	assert.Equal(t, learnedAt, entryOf(&entry{id: "m-0", status: stopped, stoppedAt: held}, m, learnedAt).stoppedAt,
		"another Machine of the name is another stop")
	assert.True(t, entryOf(nil, machineapi.Machine{ID: "m-1", Status: machineapi.Status{Phase: machineapi.PhaseStopped}}, learnedAt).stoppedAt.IsZero(),
		"a stop by the caller has no time")
}

func TestApply_AStopByTheCallerHasNoReason(t *testing.T) {
	p, warnings := stopProvider(t)

	p.apply(t.Context(), statusEvent(machineapi.Status{Phase: machineapi.PhaseStopped}, learnedAt))

	ws, err := p.Get(t.Context(), "box")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.Status{Phase: v1alpha1.PhaseStopped}, ws.Status)
	assert.False(t, ws.Status.StoppedByPlace())
	assert.Empty(t, warnings())
}
