package worker_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	"github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
)

// bots is the side Bots and what they hold, faked, over a real
// Repository.
type bots struct {
	t          *testing.T
	repository *sqlite.Repository
	now        time.Time
	// running are the side Bots at work.
	running map[string]bool
	stopped []string
	// ended are the messages the daemon was told to run no more.
	ended   []string
	deleted []string
	// onEnd is called as the daemon has ended a worker's turns.
	onEnd func()
	// followed is the turns in hand at the last Follow, by their
	// messages.
	followed map[string]bool
	// noFollow has every Follow fail, and failFollow the one that many
	// from now, the next being 1.
	noFollow   bool
	failFollow int
}

func newBots(t *testing.T) *bots {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for _, bot := range []string{"scout", "mira"} {
		_, err := db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, '')", bot, bot)
		require.NoError(t, err)
	}
	return &bots{t: t, repository: sqlite.New(db), now: time.Unix(1000, 0).UTC(), running: map[string]bool{}}
}

func (b *bots) clock() time.Time { return b.now }

func (b *bots) End(_ context.Context, side string, ids []string) error {
	delete(b.running, side)
	b.stopped = append(b.stopped, side)
	b.ended = append(b.ended, ids...)
	if b.onEnd != nil {
		b.onEnd()
	}
	return nil
}

func (b *bots) Delete(_ context.Context, side string) error {
	b.deleted = append(b.deleted, side)
	return nil
}

func (b *bots) Follow(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.failFollow--
	if b.noFollow || b.failFollow == 0 {
		return errors.New("the keyring is locked")
	}
	turns, err := b.repository.TurnsIn(ctx, worker.TurnGiven)
	require.NoError(b.t, err)
	b.followed = map[string]bool{}
	for _, turn := range turns {
		b.followed[turn.ID] = true
	}
	return nil
}

func draft(bot, name string) worker.Draft {
	return worker.Draft{
		Bot: bot, Chat: bot, Name: name, Work: "work", StartedBy: "task",
		Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
	}
}

// begin has w's queued turn given, as the daemon would run it.
func (b *bots) begin(t *testing.T, w worker.Worker) {
	t.Helper()
	turns, err := b.repository.Turns(t.Context(), w.ID)
	require.NoError(t, err)
	_, err = b.repository.BeginTurn(t.Context(), turns[len(turns)-1].ID, b.now)
	require.NoError(t, err)
	b.running[w.SideBot] = true
	require.NoError(t, b.Follow(t.Context()))
}

func newService(t *testing.T) (*pc, *worker.Service) {
	t.Helper()
	p := newPC(t, 8)
	return p, p.service
}

func TestService_KeepsAStartedWorkersWorkAsItsFirstTurn(t *testing.T) {
	_, service := newService(t)
	w, err := service.Start(t.Context(), draft("scout", "a"))
	require.NoError(t, err)
	d, err := service.Read(t.Context(), w.ID)
	require.NoError(t, err)
	require.Len(t, d.Turns, 1)
	assert.Equal(t, worker.TurnQueued, d.Turns[0].State)
	assert.Equal(t, "work", d.Turns[0].Words)
	assert.Equal(t, worker.StateWaiting, d.State)
}

func TestService_RefusesPastItsLimitsAndKeepsEverything(t *testing.T) {
	b, service := newService(t)
	start := func(bot, name string) worker.Worker {
		t.Helper()
		w, err := service.Start(t.Context(), draft(bot, name))
		require.NoError(t, err)
		return w
	}
	dismiss := func(w worker.Worker) {
		t.Helper()
		_, err := service.Dismiss(t.Context(), w.ID, worker.WhyByLead)
		require.NoError(t, err)
	}
	var all []worker.Worker
	for i := range worker.MaxHeld {
		all = append(all, start("scout", fmt.Sprint(i)))
	}
	_, err := service.Start(t.Context(), draft("scout", "one more"))
	assert.ErrorIs(t, err, worker.ErrTooMany)
	held, err := service.List(t.Context(), "scout", "scout")
	require.NoError(t, err)
	assert.Len(t, held, worker.MaxHeld)
	start("mira", "another bot's")

	var last worker.Worker
	for i := range worker.MaxStartsAnHour - worker.MaxHeld {
		dismiss(all[i])
		last = start("scout", fmt.Sprint("again ", i))
	}
	dismiss(last)
	_, err = service.Start(t.Context(), draft("scout", "one more"))
	assert.ErrorIs(t, err, worker.ErrTooOften, "dismissing frees a place and not the hour's count")
	b.now = b.now.Add(time.Hour)
	_, err = service.Start(t.Context(), draft("scout", "one more"))
	assert.NoError(t, err)
}

func TestService_StopsTheBotBeforeAWorkerReadsAsStopped(t *testing.T) {
	b, service := newService(t)
	a, err := service.Start(t.Context(), draft("scout", "a"))
	require.NoError(t, err)
	second, err := service.Start(t.Context(), draft("scout", "b"))
	require.NoError(t, err)
	b.begin(t, a)
	b.begin(t, second)
	_, err = service.Tell(t.Context(), a.ID, "more")
	require.NoError(t, err)
	require.NoError(t, service.StopAll(t.Context(), "scout", "scout", worker.WhyByPerson))
	assert.Empty(t, b.running)
	assert.ElementsMatch(t, []string{a.SideBot, second.SideBot}, b.stopped)
	var messages []string
	for _, id := range []string{a.ID, second.ID} {
		turns, err := b.repository.Turns(t.Context(), id)
		require.NoError(t, err)
		for _, turn := range turns {
			messages = append(messages, turn.ID)
		}
	}
	assert.ElementsMatch(t, messages, b.ended, "the turn in hand and the one queued")
	assert.Empty(t, b.followed, "an ended turn is followed by its bot holding nothing")
	for _, id := range []string{a.ID, second.ID} {
		d, err := service.Read(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, worker.StateStopped, d.State)
		for _, turn := range d.Turns {
			assert.NotContains(t, []worker.TurnState{worker.TurnQueued, worker.TurnGiven}, turn.State)
		}
	}
}

func TestService_FinishesAStopItsCallerNoLongerWaitsFor(t *testing.T) {
	b, service := newService(t)
	w, err := service.Start(t.Context(), draft("scout", "a"))
	require.NoError(t, err)
	b.begin(t, w)
	ctx, cancel := context.WithCancel(t.Context())
	b.onEnd = cancel
	got, err := service.Stop(ctx, w.ID, worker.WhyByPerson)
	require.NoError(t, err)
	assert.Equal(t, worker.StateStopped, got.State)
	assert.Empty(t, b.followed, "the stopped bot holds nothing")
}

// Only a worker of which files are kept has its bot deleted.
func TestService_DeletesOnlyKeptFiles(t *testing.T) {
	b, service := newService(t)
	w, err := service.Start(t.Context(), draft("scout", "a"))
	require.NoError(t, err)

	assert.ErrorIs(t, service.DeleteFiles(t.Context(), w.ID), worker.ErrNoFiles)
	assert.Empty(t, b.deleted)

	size := int64(12)
	require.NoError(t, b.repository.SetKept(t.Context(), w.ID, &size))
	require.NoError(t, service.DeleteFiles(t.Context(), w.ID))

	assert.Equal(t, []string{w.SideBot}, b.deleted)
	kept, err := service.Kept(t.Context(), "scout")
	require.NoError(t, err)
	assert.Empty(t, kept)
}
