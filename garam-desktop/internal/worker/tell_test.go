package worker_test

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

var _ message.Workers = (*worker.Teller)(nil)

// waker keeps what it was told, as often as it was.
type waker struct {
	told []message.WorkerEvent
	err  error
}

func (w *waker) WorkerEnded(_ context.Context, e message.WorkerEvent) error {
	if w.err == nil {
		w.told = append(w.told, e)
	}
	return w.err
}

// one answers a Teller over b and a worker of scout with its turn given.
func (b *bots) one(t *testing.T) (*worker.Teller, *waker, worker.Worker, string) {
	t.Helper()
	w := worker.Worker{
		ID: "w1", Bot: "scout", Chat: "scout", SideBot: "side-1", Name: "docs", Work: "write it", StartedBy: "task",
		Beginner: worker.Beginner{Kind: worker.BeginnerBot, ID: "mira"}, Isolation: "on", Marks: message.MarkAway, Created: b.now,
	}
	require.NoError(t, b.repository.Create(t.Context(), w, worker.Turn{ID: "t1", Worker: "w1", Words: "write it", Queued: b.now}))
	b.begin(t, w)
	told := &waker{}
	return worker.NewTeller(b.repository, told), told, w, "t1"
}

func TestTeller_TellsEachEndedTurnOnce(t *testing.T) {
	b := newBots(t)
	teller, told, w, turn := b.one(t)
	require.NoError(t, teller.Tell(t.Context()))
	assert.Empty(t, told.told, "it works still")
	_, err := b.repository.EndTurn(t.Context(), turn, "done it", "", b.now)
	require.NoError(t, err)

	told.err = errors.New("the store is busy")
	require.Error(t, teller.Tell(t.Context()))
	told.err = nil
	require.NoError(t, teller.Tell(t.Context()))
	require.NoError(t, teller.Tell(t.Context()))

	assert.Equal(t, []message.WorkerEvent{{Bot: "scout", Worker: "w1", Turn: turn}}, told.told)
	got, err := teller.Ended(t.Context(), w.ID, turn)
	require.NoError(t, err)
	assert.Equal(t, message.EndedWorker{
		Bot: "scout", Chat: "scout", Name: "docs", Work: "write it", StartedBy: "task", Beginner: w.Beginner,
		Marks: message.MarkAway, Isolation: "on", How: message.WorkerDone, Words: "done it",
	}, got)
}

func TestTeller_SaysHowATurnEnded(t *testing.T) {
	ask := func(t *testing.T, b *bots) {
		require.NoError(t, b.repository.Ask(t.Context(), worker.Question{
			ID: "q1", Worker: "w1", Turn: "t1", Text: "Which colour?", Asked: b.now,
		}))
	}
	end := func(t *testing.T, b *bots, failed worker.Why) {
		_, err := b.repository.EndTurn(t.Context(), "t1", "I stopped here", failed, b.now)
		require.NoError(t, err)
	}
	cases := []struct {
		name  string
		then  func(t *testing.T, b *bots)
		how   message.WorkerEnd
		words string
		// failed is why it failed, empty for no failure.
		failed string
		over   bool
	}{
		{name: "a question", how: message.WorkerAsked, words: "Which colour?",
			then: func(t *testing.T, b *bots) { ask(t, b); end(t, b, "") }},
		{name: "a question that was answered", how: message.WorkerAsked, words: "Which colour?", over: true,
			then: func(t *testing.T, b *bots) {
				ask(t, b)
				end(t, b, "")
				_, err := b.repository.QueueTurn(t.Context(), worker.Turn{ID: "t2", Worker: "w1", Words: "Blue.", Queued: b.now})
				require.NoError(t, err)
			}},
		{name: "a failure", how: message.WorkerFailed, words: "I stopped here", failed: "memory",
			then: func(t *testing.T, b *bots) { end(t, b, worker.WhyMemory) }},
		{name: "of a worker dismissed since", how: message.WorkerDone, words: "I stopped here", over: true,
			then: func(t *testing.T, b *bots) {
				end(t, b, "")
				_, err := b.repository.Apply(t.Context(), "w1", worker.Event{Kind: worker.EventDismissed, Why: worker.WhyByLead}, b.now)
				require.NoError(t, err)
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBots(t)
			teller, _, _, turn := b.one(t)
			tc.then(t, b)

			got, err := teller.Ended(t.Context(), "w1", turn)

			require.NoError(t, err)
			assert.Equal(t, tc.how, got.How)
			assert.Equal(t, tc.words, got.Words)
			assert.Equal(t, tc.failed, got.Failed)
			assert.Equal(t, tc.over, got.Over)
		})
	}
}

func TestTeller_TellsOfAWorkerAPersonStoppedAndNotOfOneItsLeadDid(t *testing.T) {
	for _, by := range []worker.Why{worker.WhyByPerson, worker.WhyByLead} {
		t.Run(string(by), func(t *testing.T) {
			b := newBots(t)
			teller, told, _, turn := b.one(t)
			_, err := b.repository.Apply(t.Context(), "w1", worker.Event{Kind: worker.EventStopped, Why: by}, b.now.Add(time.Second))
			require.NoError(t, err)

			require.NoError(t, teller.Tell(t.Context()))

			of, err := teller.Ended(t.Context(), "w1", turn)
			require.NoError(t, err)
			assert.True(t, of.Over, "the turn itself is no end of the worker's own")
			if by == worker.WhyByLead {
				assert.Empty(t, told.told)
				return
			}
			require.Len(t, told.told, 1)
			stop := told.told[0].Turn
			assert.NotEqual(t, turn, stop)
			of, err = teller.Ended(t.Context(), "w1", stop)
			require.NoError(t, err)
			assert.True(t, of.Stopped)
			assert.False(t, of.Over)
			_, err = b.repository.QueueTurn(t.Context(), worker.Turn{ID: "t2", Worker: "w1", Words: "go on", Queued: b.now})
			require.NoError(t, err)
			of, err = teller.Ended(t.Context(), "w1", stop)
			require.NoError(t, err)
			assert.True(t, of.Over, "it works again")
		})
	}
}

func TestTeller_KnowsNoOther(t *testing.T) {
	b := newBots(t)
	teller, _, _, turn := b.one(t)

	_, err := teller.Ended(t.Context(), "w2", turn)
	require.ErrorIs(t, err, worker.ErrUnknown)
	_, err = teller.Ended(t.Context(), "w1", turn)
	require.ErrorIs(t, err, worker.ErrUnknown, "a turn that has not ended")
	_, _, _, err = teller.Lead(t.Context(), "w2")
	require.ErrorIs(t, err, worker.ErrUnknown)
	bot, _, name, err := teller.Lead(t.Context(), "w1")
	require.NoError(t, err)
	assert.Equal(t, []string{"scout", "docs"}, []string{bot, name})
}
