package message_test

import (
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func (h *hub) bearing(t *testing.T, task string) message.Bearing {
	t.Helper()
	said, err := h.TurnBearing(t.Context(), "mira", task)
	require.NoError(t, err)
	return said
}

// A narrow mark is of one repository's writers until the turn takes any
// other outside words, and a wake of garam's has it still (ADR-0510).
func TestMarkWriters_IsNarrowUntilOtherOutsideWords(t *testing.T) {
	const r, other = 100, 200
	for name, c := range map[string]struct {
		took    func(t *testing.T, h *hub, task string)
		writers int64
	}{
		"one repository": {writers: r, took: func(t *testing.T, h *hub, task string) {
			require.NoError(t, h.MarkWriters(t.Context(), "mira", task, r))
		}},
		"two repositories": {took: func(t *testing.T, h *hub, task string) {
			require.NoError(t, h.MarkWriters(t.Context(), "mira", task, r))
			require.NoError(t, h.MarkWriters(t.Context(), "mira", task, other))
			require.NoError(t, h.MarkWriters(t.Context(), "mira", task, r))
		}},
		"other words after": {took: func(t *testing.T, h *hub, task string) {
			require.NoError(t, h.MarkWriters(t.Context(), "mira", task, r))
			require.NoError(t, h.MarkTurn(t.Context(), "mira", task, message.MarkOutside))
		}},
		"other words before": {took: func(t *testing.T, h *hub, task string) {
			require.NoError(t, h.MarkTurn(t.Context(), "mira", task, message.MarkOutside))
			require.NoError(t, h.MarkWriters(t.Context(), "mira", task, r))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h, start := working(t)

			c.took(t, h, start.ID)

			assert.Equal(t, message.Bearing{Marks: message.MarkOutside, Writers: c.writers}, h.bearing(t, start.ID))
			_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
			if c.writers == 0 {
				assert.Error(t, err, "nothing marked otherwise starts itself")
				return
			}
			require.NoError(t, err)
			h.end(t, "mira", start.ID, "done")
			h.later = 2 * time.Hour
			h.deliver(t)
			wakes := h.wakes(t, "mira")
			require.Len(t, wakes, 1)
			assert.Equal(t, message.Bearing{Marks: message.MarkOutside, Writers: r}, h.bearing(t, wakes[0].ID))
		})
	}
}

// A worker's words and its start's are narrow together only where both
// are of the one repository.
func TestDeliver_AWorkersWakeKeepsANarrowMarkOfOneRepository(t *testing.T) {
	const r, other = 100, 200
	for name, c := range map[string]struct{ worker, writers int64 }{
		"the same":   {worker: r, writers: r},
		"another":    {worker: other},
		"not narrow": {},
	} {
		t.Run(name, func(t *testing.T) {
			h, start := working(t)
			require.NoError(t, h.MarkWriters(t.Context(), "mira", start.ID, r))
			h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
			w := started(start, theOwner, "docs")
			w.Marks, w.Writers = message.MarkOutside, c.worker
			h.ended(t, w)

			turn, _ := h.woken(t)

			assert.Equal(t, message.Bearing{Marks: message.MarkOutside, Writers: c.writers}, h.bearing(t, turn.ID))
		})
	}
}

// A wake judged again takes what its worker bears by then, though the
// mark reads the same.
func TestDeliver_AWorkerWidenedMeanwhileWidensItsWake(t *testing.T) {
	const r = 100
	h, start := working(t)
	require.NoError(t, h.MarkWriters(t.Context(), "mira", start.ID, r))
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
	w := started(start, theOwner, "docs")
	w.Marks, w.Writers = message.MarkOutside, r
	e := h.ended(t, w)
	h.deliver(t) // the wake is made, and not given yet
	require.Len(t, h.wakes(t, "mira"), 1)
	w.Writers = 0
	h.workers[e.Turn] = w
	h.deliver(t) // it is judged again

	turn, _ := h.woken(t)

	assert.Equal(t, message.Bearing{Marks: message.MarkOutside}, h.bearing(t, turn.ID))
}

// A shell that reached GitHub read what may be anyone's words, so the
// turn's mark is broad and its reply bears it.
func TestDeliver_ATurnThatReachedGitHubIsMarkedBroadly(t *testing.T) {
	for name, narrow := range map[string]bool{"unmarked": false, "marked narrowly": true} {
		t.Run(name, func(t *testing.T) {
			h, start := working(t)
			if narrow {
				require.NoError(t, h.MarkWriters(t.Context(), "mira", start.ID, 100))
			}
			h.reached = true

			h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)

			assert.Equal(t, message.Bearing{Marks: message.MarkOutside}, h.bearing(t, start.ID))
		})
	}
}
