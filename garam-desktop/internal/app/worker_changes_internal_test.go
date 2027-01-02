package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// written is records whose every write answers err.
type written struct {
	worker.Repository
	err error
}

func (w written) Create(context.Context, worker.Worker, worker.Turn) error { return w.err }
func (w written) Apply(context.Context, string, worker.Event, time.Time) (worker.Worker, error) {
	return worker.Worker{}, w.err
}
func (w written) SetKept(context.Context, string, *int64) error { return w.err }
func (w written) FailTurn(context.Context, string, worker.Why, time.Time) (worker.Worker, error) {
	return worker.Worker{}, w.err
}
func (w written) QueueTurn(context.Context, worker.Turn) (worker.Worker, error) {
	return worker.Worker{}, w.err
}
func (w written) BeginTurn(context.Context, string, time.Time) (worker.Worker, error) {
	return worker.Worker{}, w.err
}
func (w written) EndTurn(context.Context, string, string, worker.Why, time.Time) (worker.Worker, error) {
	return worker.Worker{}, w.err
}
func (w written) RequeueTurn(context.Context, string, worker.Event, time.Time) (worker.Worker, error) {
	return worker.Worker{}, w.err
}
func (w written) Ask(context.Context, worker.Question) error { return w.err }
func (w written) Forget(context.Context, string) error       { return w.err }

func TestChangingWorkers_TellsOfEachWriteThatIsMade(t *testing.T) {
	for name, err := range map[string]error{"made": nil, "refused": errors.New("refused")} {
		t.Run(name, func(t *testing.T) {
			told := 0
			r := changingWorkers{Repository: written{err: err}, changed: func() { told++ }}
			ctx, at := t.Context(), time.Time{}

			_ = r.Create(ctx, worker.Worker{}, worker.Turn{})
			_, _ = r.Apply(ctx, "w", worker.Event{}, at)
			_ = r.SetKept(ctx, "w", nil)
			_, _ = r.FailTurn(ctx, "t", "", at)
			_, _ = r.QueueTurn(ctx, worker.Turn{})
			_, _ = r.BeginTurn(ctx, "t", at)
			_, _ = r.EndTurn(ctx, "t", "", "", at)
			_, _ = r.RequeueTurn(ctx, "t", worker.Event{}, at)
			_ = r.Ask(ctx, worker.Question{})
			_ = r.Forget(ctx, "bot")

			want := 10
			if err != nil {
				want = 0
			}
			assert.Equal(t, want, told)
		})
	}
}

// running is the messages with three tasks of theirs in hand.
type running struct{ message.Service }

func (running) GivenTasks(context.Context) (int, error) { return 3, nil }

func TestWorkerBusy_CountsTheErrandsAtWork(t *testing.T) {
	n, err := workerBusy{messages: running{}, errands: func() int { return 2 }}.InHand(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 5, n)
}

// declaring is a daemon that declares whatever it is asked to.
type declaring struct{ worker.Daemon }

func (declaring) Declare(context.Context, worker.Worker) error { return nil }

func TestNarrowedWorkers_DeclaresNoBotThatCannotBeNarrowed(t *testing.T) {
	var asked []string
	refused := errors.New("the daemon is off")
	n := narrowedWorkers{Daemon: declaring{}, narrow: func(_ context.Context, bot, side string) error {
		asked = append(asked, bot+" "+side)
		return refused
	}}

	require.ErrorIs(t, n.Declare(t.Context(), worker.Worker{Bot: "mira", SideBot: "side-1"}), refused)
	assert.Equal(t, []string{"mira side-1"}, asked)
}
