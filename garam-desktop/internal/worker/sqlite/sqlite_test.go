package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	"github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
)

func open(t *testing.T, path string) (*sql.DB, *sqlite.Repository) {
	t.Helper()
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db, sqlite.New(db)
}

// fresh is a repository of a hub that has the bots scout and mira.
func fresh(t *testing.T) (*sql.DB, *sqlite.Repository) {
	t.Helper()
	db, r := open(t, filepath.Join(t.TempDir(), "hub.db"))
	for _, bot := range []string{"scout", "mira"} {
		_, err := db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, '')", bot, bot)
		require.NoError(t, err)
	}
	return db, r
}

func at(second int64) time.Time { return time.Unix(second, 0).UTC() }

func newWorker(id string) (worker.Worker, worker.Turn) {
	return worker.Worker{
			ID: id, Bot: "scout", Chat: "scout", SideBot: "scout-" + id, Name: "tests " + id, Work: "run them",
			Model: "small", StartedBy: "task1", Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
			Isolation: "on", Created: at(1),
		},
		worker.Turn{ID: id + "-t1", Worker: id, Words: "run them", Queued: at(1)}
}

func create(ctx context.Context, t *testing.T, r *sqlite.Repository, id string) {
	t.Helper()
	w, turn := newWorker(id)
	require.NoError(t, r.Create(ctx, w, turn))
}

func turns(ctx context.Context, t *testing.T, r *sqlite.Repository, id string) map[string]worker.TurnState {
	t.Helper()
	all, err := r.Turns(ctx, id)
	require.NoError(t, err)
	states := map[string]worker.TurnState{}
	for _, turn := range all {
		states[turn.ID] = turn.State
	}
	return states
}

func TestRepository_ReadsTheSameAfterTheAppStartsAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, r := open(t, path)
	_, err := db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES ('scout', 'bot', 'scout', '')")
	require.NoError(t, err)
	w, first := newWorker("w1")
	w.Beginner = worker.Beginner{Kind: worker.BeginnerBot, ID: "mira"}
	w.Given = []worker.Item{{Kind: worker.ItemConnection, ID: "o1", Name: "crm"}, {Kind: worker.ItemConnector, ID: "c1", Name: "mail"}, {Kind: worker.ItemSecret, ID: "s1", Name: "token"}}
	w.Clones = []worker.Clone{{Folder: "app", Name: "app", Branch: "worker/tests", Base: "abc"}}
	require.NoError(t, r.Create(t.Context(), w, first))
	_, err = r.BeginTurn(t.Context(), first.ID, at(2))
	require.NoError(t, err)
	require.NoError(t, r.Ask(t.Context(), worker.Question{ID: "q1", Worker: "w1", Turn: first.ID, Text: "which?", Asked: at(3)}))
	_, err = r.EndTurn(t.Context(), first.ID, "asked", "", at(4))
	require.NoError(t, err)
	require.NoError(t, r.Told(t.Context(), first.ID))
	require.NoError(t, r.KeepClone(t.Context(), "w1", worker.Clone{Folder: "app", Name: "app", Branch: "worker/tests", Base: "abc", Taken: "def"}))
	require.NoError(t, db.Close())

	_, r = open(t, path)
	got, err := r.Worker(t.Context(), "w1")
	require.NoError(t, err)
	want := w
	want.Status = worker.Status{State: worker.StateAsking, Since: at(4)}
	want.HeldAny, want.Spoken = true, at(1)
	want.Clones = []worker.Clone{{Folder: "app", Name: "app", Branch: "worker/tests", Base: "abc", Taken: "def"}}
	assert.Equal(t, want, got)
	all, err := r.Workers(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, []worker.Worker{want}, all)
	side, found, err := r.BySideBot(t.Context(), "scout-w1")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, want, side)
	_, found, err = r.BySideBot(t.Context(), "scout")
	require.NoError(t, err)
	assert.False(t, found)
	kept, err := r.Turns(t.Context(), "w1")
	require.NoError(t, err)
	assert.Equal(t, []worker.Turn{{
		Place: 1, ID: first.ID, Worker: "w1", Words: "run them", State: worker.TurnEnded,
		Queued: at(1), Began: at(2), Ended: at(4), Result: "asked", Told: true,
	}}, kept)
	questions, err := r.Questions(t.Context(), "w1")
	require.NoError(t, err)
	assert.Equal(t, []worker.Question{{ID: "q1", Worker: "w1", Turn: first.ID, Text: "which?", Asked: at(3)}}, questions)
	_, err = r.Worker(t.Context(), "w2")
	assert.ErrorIs(t, err, worker.ErrUnknown)
}

func TestRepository_KeepsANameOnceInAChat(t *testing.T) {
	_, r := fresh(t)
	create(t.Context(), t, r, "w1")
	again := func(id string, change func(*worker.Worker)) error {
		w, turn := newWorker(id)
		w.Name = "tests w1"
		change(&w)
		return r.Create(t.Context(), w, turn)
	}
	assert.ErrorIs(t, again("w2", func(*worker.Worker) {}), worker.ErrNameTaken)
	assert.NoError(t, again("w3", func(w *worker.Worker) { w.Chat = "chat2" }), "another chat")
	assert.NoError(t, again("w4", func(w *worker.Worker) { w.Bot, w.Chat = "mira", "mira" }), "another bot")
	_, err := r.Apply(t.Context(), "w1", worker.Event{Kind: worker.EventDismissed, Why: worker.WhyByLead}, at(2))
	require.NoError(t, err)
	assert.NoError(t, again("w5", func(*worker.Worker) {}), "a dismissed worker's name is free")
}

func TestRepository_NeverTakesAMarkAway(t *testing.T) {
	_, r := fresh(t)
	create(t.Context(), t, r, "w1")
	require.NoError(t, r.Mark(t.Context(), "w1", message.MarkOutside))
	require.NoError(t, r.Mark(t.Context(), "w1", 0))
	require.NoError(t, r.Mark(t.Context(), "w1", message.MarkAway))
	got, err := r.Worker(t.Context(), "w1")
	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside|message.MarkAway, got.Marks)
	assert.ErrorIs(t, r.Mark(t.Context(), "w9", message.MarkOutside), worker.ErrUnknown)
}

func TestRepository_AWorkersWordsAnswerAndMakeItWait(t *testing.T) {
	_, r := fresh(t)
	create(t.Context(), t, r, "w1")
	_, err := r.BeginTurn(t.Context(), "w1-t1", at(2))
	require.NoError(t, err)
	require.NoError(t, r.Ask(t.Context(), worker.Question{ID: "q1", Worker: "w1", Turn: "w1-t1", Text: "which?", Asked: at(3)}))
	// What the lead says before the turn is over answers nothing.
	got, err := r.QueueTurn(t.Context(), worker.Turn{ID: "w1-t2", Worker: "w1", Words: "the first", Queued: at(4)})
	require.NoError(t, err)
	assert.Equal(t, worker.StateWorking, got.State)
	assert.Equal(t, at(4), got.Spoken)
	questions, err := r.Questions(t.Context(), "w1")
	require.NoError(t, err)
	assert.Empty(t, questions[0].Answer)
	assert.True(t, questions[0].Answered.IsZero())

	queued, err := r.TurnsIn(t.Context(), worker.TurnQueued)
	require.NoError(t, err)
	require.Len(t, queued, 1)
	_, err = r.BeginTurn(t.Context(), "w1-t2", at(5))
	assert.ErrorIs(t, err, worker.ErrState, "one turn at a time")

	got, err = r.EndTurn(t.Context(), "w1-t1", "half", "", at(6))
	require.NoError(t, err)
	assert.Equal(t, worker.Status{State: worker.StateWaiting, Why: worker.WhyRoom, Since: at(6)}, got.Status)
	_, err = r.EndTurn(t.Context(), "w1-t1", "again", "", at(7))
	assert.ErrorIs(t, err, worker.ErrState, "a turn ends once")
	_, err = r.BeginTurn(t.Context(), "w1-t1", at(7))
	assert.ErrorIs(t, err, worker.ErrState, "a turn is given once")

	_, err = r.BeginTurn(t.Context(), "w1-t2", at(8))
	require.NoError(t, err)
	got, err = r.EndTurn(t.Context(), "w1-t2", "all pass", "", at(9))
	require.NoError(t, err)
	assert.Equal(t, worker.StateDone, got.State)
	got, err = r.QueueTurn(t.Context(), worker.Turn{ID: "w1-t3", Worker: "w1", Words: "more", Queued: at(10)})
	require.NoError(t, err)
	assert.Equal(t, worker.StateWaiting, got.State)
	questions, err = r.Questions(t.Context(), "w1")
	require.NoError(t, err)
	assert.Equal(t, "more", questions[0].Answer, "said once the turn that asked is over")
	assert.Equal(t, at(10), questions[0].Answered)
	_, err = r.BeginTurn(t.Context(), "w1-t3", at(11))
	require.NoError(t, err)
	got, err = r.EndTurn(t.Context(), "w1-t3", "", worker.WhyMemory, at(12))
	require.NoError(t, err)
	assert.Equal(t, worker.Status{State: worker.StateFailed, Why: worker.WhyMemory, Since: at(12)}, got.Status)
}

// The lead is told of each turn's end by the turn, since a worker with
// words already waiting reads as waiting at once.
func TestRepository_AnEndBeforeWaitingWordsIsStillTheLeadsToRead(t *testing.T) {
	_, r := fresh(t)
	create(t.Context(), t, r, "w1")
	create(t.Context(), t, r, "w2")
	for _, id := range []string{"w1", "w2"} {
		_, err := r.BeginTurn(t.Context(), id+"-t1", at(2))
		require.NoError(t, err)
		_, err = r.QueueTurn(t.Context(), worker.Turn{ID: id + "-t2", Worker: id, Words: "and then", Queued: at(3)})
		require.NoError(t, err)
	}

	got, err := r.EndTurn(t.Context(), "w1-t1", "", worker.WhyEngine, at(4))
	require.NoError(t, err)
	assert.Equal(t, worker.StateWaiting, got.State)
	all, err := r.Turns(t.Context(), "w1")
	require.NoError(t, err)
	assert.Equal(t, worker.WhyEngine, all[0].Failed)
	assert.False(t, all[0].Told)
	assert.Empty(t, all[1].Failed)

	require.NoError(t, r.Ask(t.Context(), worker.Question{ID: "q1", Worker: "w2", Turn: "w2-t1", Text: "which?", Asked: at(4)}))
	got, err = r.EndTurn(t.Context(), "w2-t1", "", "", at(5))
	require.NoError(t, err)
	assert.Equal(t, worker.StateWaiting, got.State)
	questions, err := r.Questions(t.Context(), "w2")
	require.NoError(t, err)
	assert.Equal(t, []worker.Question{{ID: "q1", Worker: "w2", Turn: "w2-t1", Text: "which?", Asked: at(4)}}, questions,
		"words that waited before it was asked do not answer it")
	all, err = r.Turns(t.Context(), "w2")
	require.NoError(t, err)
	assert.Equal(t, worker.TurnEnded, all[0].State)
	assert.False(t, all[0].Told)
}

func TestRepository_StoppingOrDismissingLeavesNoTurnToRun(t *testing.T) {
	for _, e := range []worker.Event{
		{Kind: worker.EventStopped, Why: worker.WhyByPerson},
		{Kind: worker.EventDismissed, Why: worker.WhyIdle},
	} {
		_, r := fresh(t)
		create(t.Context(), t, r, "w1")
		create(t.Context(), t, r, "w2")
		_, err := r.BeginTurn(t.Context(), "w1-t1", at(2))
		require.NoError(t, err)
		_, err = r.QueueTurn(t.Context(), worker.Turn{ID: "w1-t2", Worker: "w1", Words: "more", Queued: at(3)})
		require.NoError(t, err)

		_, err = r.Apply(t.Context(), "w1", e, at(4))
		require.NoError(t, err)
		assert.Equal(t, map[string]worker.TurnState{"w1-t1": worker.TurnEnded, "w1-t2": worker.TurnDropped}, turns(t.Context(), t, r, "w1"), e.Kind)
		assert.Equal(t, map[string]worker.TurnState{"w2-t1": worker.TurnQueued}, turns(t.Context(), t, r, "w2"), "another's stays")
		_, err = r.EndTurn(t.Context(), "w1-t1", "late", "", at(5))
		assert.ErrorIs(t, err, worker.ErrState, "the end of a turn that was cut changes nothing")
	}
}

func TestRepository_KeepsNothingOfARefusedChange(t *testing.T) {
	_, r := fresh(t)
	create(t.Context(), t, r, "w1")
	_, err := r.Apply(t.Context(), "w1", worker.Event{Kind: worker.EventDismissed, Why: worker.WhyByLead}, at(2))
	require.NoError(t, err)
	_, err = r.QueueTurn(t.Context(), worker.Turn{ID: "w1-t2", Worker: "w1", Words: "more", Queued: at(3)})
	assert.ErrorIs(t, err, worker.ErrState)
	assert.Equal(t, map[string]worker.TurnState{"w1-t1": worker.TurnDropped}, turns(t.Context(), t, r, "w1"))
	_, err = r.BeginTurn(t.Context(), "w1-t1", at(3))
	assert.ErrorIs(t, err, worker.ErrState)

	marked, turn := newWorker("w2")
	marked.Marks = message.MarkOutside
	marked.Given = []worker.Item{{Kind: worker.ItemSecret, ID: "s1", Name: "token"}}
	assert.ErrorIs(t, r.Create(t.Context(), marked, turn), worker.ErrInvalid)
	_, err = r.Worker(t.Context(), "w2")
	assert.ErrorIs(t, err, worker.ErrUnknown)
}

func TestRepository_AsksInTheGivenTurnOfTheWorkerAlone(t *testing.T) {
	_, r := fresh(t)
	create(t.Context(), t, r, "w1")
	create(t.Context(), t, r, "w2")
	ask := worker.Question{ID: "q1", Worker: "w1", Turn: "w1-t1", Text: "which?", Asked: at(2)}
	assert.ErrorIs(t, r.Ask(t.Context(), ask), worker.ErrState, "not given yet")
	_, err := r.BeginTurn(t.Context(), "w1-t1", at(2))
	require.NoError(t, err)
	other := ask
	other.Worker = "w2"
	assert.ErrorIs(t, r.Ask(t.Context(), other), worker.ErrInvalid)
	require.NoError(t, r.Ask(t.Context(), ask))
}

func TestRepository_KeepsTheSizeOfWhatIsLeft(t *testing.T) {
	_, r := fresh(t)
	create(t.Context(), t, r, "w1")
	size := int64(0)
	require.NoError(t, r.SetKept(t.Context(), "w1", &size))
	got, err := r.Worker(t.Context(), "w1")
	require.NoError(t, err)
	require.NotNil(t, got.Kept, "a kept folder of no size is still kept")
	require.NoError(t, r.SetKept(t.Context(), "w1", nil))
	got, err = r.Worker(t.Context(), "w1")
	require.NoError(t, err)
	assert.Nil(t, got.Kept)
}

func TestRepository_GoesWithItsBot(t *testing.T) {
	db, r := fresh(t)
	create(t.Context(), t, r, "w1")
	_, err := db.ExecContext(t.Context(), "DELETE FROM participants WHERE id = 'scout'")
	require.NoError(t, err)
	all, err := r.Workers(t.Context(), "")
	require.NoError(t, err)
	assert.Empty(t, all)
	queued, err := r.TurnsIn(t.Context(), worker.TurnQueued)
	require.NoError(t, err)
	assert.Empty(t, queued)
}

func TestRepository_AMarkIsNotNarrow(t *testing.T) {
	_, r := fresh(t)
	w, turn := newWorker("w1")
	w.Marks, w.Writers = message.MarkOutside, 100
	require.NoError(t, r.Create(t.Context(), w, turn))
	require.NoError(t, r.Mark(t.Context(), "w1", message.MarkAway))
	got, err := r.Worker(t.Context(), "w1")
	require.NoError(t, err)
	assert.EqualValues(t, 100, got.Writers)
	require.NoError(t, r.Mark(t.Context(), "w1", message.MarkOutside))
	got, err = r.Worker(t.Context(), "w1")
	require.NoError(t, err)
	assert.Zero(t, got.Writers)
}
