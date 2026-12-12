package botaccess_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	botaccesssqlite "github.com/garamsh/garam/garam-desktop/internal/botaccess/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

var start = time.Date(2026, time.December, 13, 9, 0, 0, 0, time.UTC)

// principals knows which bots are registered, with which organization,
// whether that is still active, and which organizations each bot is shown
// to. A bot in fails has no standing it can read.
type principals struct {
	registered map[string]string
	ended      map[string]bool
	showing    map[string][]string
	fails      map[string]bool
}

func (p principals) Standing(_ context.Context, bot string) (string, botaccess.Standing, error) {
	if p.fails[bot] {
		return "", "", errors.New("the registrations cannot be read")
	}
	org, ok := p.registered[bot]
	switch {
	case !ok:
		return "", botaccess.NotRegistered, nil
	case p.ended[bot]:
		return org, botaccess.Ended, nil
	}
	return org, botaccess.Registered, nil
}

func (p principals) Showing(_ context.Context, bot string) ([]string, error) {
	return p.showing[bot], nil
}

// tracer records what each organization was told. A bot in down has
// its organization not answering, and one in ended has its registration
// ended.
type tracer struct {
	down  map[string]bool
	ended map[string]bool
	// hangs is the bots whose organization takes the call and never
	// answers; entered says one reached it.
	hangs   map[string]bool
	entered chan string
	mu      sync.Mutex
	told    []botaccess.Entry
}

func (t *tracer) Trace(ctx context.Context, e botaccess.Entry) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hangs[e.Bot] {
		t.entered <- e.Bot
		t.mu.Unlock()
		<-ctx.Done()
		t.mu.Lock()
		return ctx.Err()
	}
	if t.ended[e.Bot] {
		return botaccess.ErrEnded
	}
	if t.down[e.Bot] {
		return errors.New("garam.sh does not answer")
	}
	t.told = append(t.told, e)
	return nil
}

type rig struct {
	svc        botaccess.Service
	tracer     *tracer
	principals principals
	now        *time.Time
}

func newRig(t *testing.T) rig {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA foreign_keys = OFF")
	require.NoError(t, err)
	now := start
	tr := &tracer{down: map[string]bool{}, ended: map[string]bool{}, hangs: map[string]bool{}, entered: make(chan string, 8)}
	p := principals{
		registered: map[string]string{"orgbot": "acme", "otherbot": "globex", "goneBot": "acme"},
		ended:      map[string]bool{"goneBot": true},
		showing:    map[string][]string{"helper": {"globex"}},
		fails:      map[string]bool{},
	}
	return rig{
		svc:    botaccess.NewService(botaccesssqlite.New(db), p, tr, func() time.Time { return now }),
		tracer: tr, principals: p, now: &now,
	}
}

func open(t *testing.T, r rig, actor, bot string, target botaccess.Target) (botaccess.Opened, error) {
	t.Helper()
	return r.svc.Open(t.Context(), botaccess.Request{Actor: actor, Bot: bot, Target: target})
}

func TestOpen_Denied(t *testing.T) {
	r := newRig(t)
	for _, target := range []botaccess.Target{botaccess.TargetMailbox, botaccess.TargetChat} {
		for _, bot := range []string{"owner", "helper", "otherbot"} {
			_, err := open(t, r, "orgbot", bot, target)
			assert.ErrorIs(t, err, botaccess.ErrDenied, "a registered bot opens %s of %s", target, bot)
		}
		// The control: the same open by the owner and by a personal bot is
		// allowed, so the refusal is the table's and not the setup's.
		for _, actor := range []string{"owner", "helper"} {
			_, err := open(t, r, actor, "otherbot", target)
			assert.NoError(t, err, "%s opens %s of otherbot", actor, target)
		}
	}
	record, err := r.svc.Record(t.Context(), "helper")
	require.NoError(t, err)
	assert.Empty(t, record, "a refused open writes nothing")
}

func TestOpen_ABotWhoseRegistrationEndedOpensNothing(t *testing.T) {
	r := newRig(t)
	for _, bot := range []string{"owner", "helper", "orgbot", "goneBot"} {
		_, err := open(t, r, "goneBot", bot, botaccess.TargetChat)
		assert.ErrorIs(t, err, botaccess.ErrDenied, "an ended bot opens %s: it is no personal bot", bot)
	}
	record, err := r.svc.Record(t.Context(), "helper")
	require.NoError(t, err)
	assert.Empty(t, record)
}

func TestOpen_AStandingThatCannotBeReadRefusesTheOpen(t *testing.T) {
	r := newRig(t)
	r.principals.fails["helper"] = true
	_, err := open(t, r, "helper", "otherbot", botaccess.TargetChat)
	require.Error(t, err, "the actor's standing is unknown")
	assert.NotErrorIs(t, err, botaccess.ErrDenied)

	r.principals.fails["orgbot"] = true
	_, err = open(t, r, "owner", "orgbot", botaccess.TargetChat)
	require.Error(t, err, "so is the bot opened's")
	record, err := r.svc.Record(t.Context(), "orgbot")
	require.NoError(t, err)
	assert.Empty(t, record, "nothing was written on a guess")
}

func TestOpen_OwnWritesNothing(t *testing.T) {
	r := newRig(t)
	opened, err := open(t, r, "orgbot", "orgbot", botaccess.TargetMailbox)
	require.NoError(t, err)
	assert.Empty(t, opened.Notice)
	record, err := r.svc.Record(t.Context(), "orgbot")
	require.NoError(t, err)
	assert.Empty(t, record)
}

func TestOpen_OwnerOfRegisteredBotIsWrittenAndTold(t *testing.T) {
	r := newRig(t)
	opened, err := open(t, r, "owner", "orgbot", botaccess.TargetMailbox)
	require.NoError(t, err)
	assert.Empty(t, opened.Notice, "the owner is shown no notice")

	record, err := r.svc.Record(t.Context(), "orgbot")
	require.NoError(t, err)
	require.Len(t, record, 1)
	assert.Equal(t, botaccess.SubjectOwner, record[0].Subject)
	assert.Equal(t, botaccess.TargetMailbox, record[0].Target)
	assert.Equal(t, start, record[0].OpenedAt)
	assert.Equal(t, botaccess.Told, record[0].Delivery)
	require.Len(t, r.tracer.told, 1)
	assert.Equal(t, "orgbot", r.tracer.told[0].Bot)
}

func TestOpen_PersonalBotChatsWithRegisteredBotOfAnotherOrganization(t *testing.T) {
	r := newRig(t)
	opened, err := open(t, r, "helper", "orgbot", botaccess.TargetChat)
	require.NoError(t, err)
	assert.Equal(t, "acme", opened.Notice, "the helper is shown to globex, so acme's bot is another organization's")
	require.Len(t, r.tracer.told, 1)
	assert.Equal(t, botaccess.SubjectPersonalBot, r.tracer.told[0].Subject)

	// A bot of the organization the personal bot is shown to is no other.
	opened, err = open(t, r, "helper", "otherbot", botaccess.TargetChat)
	require.NoError(t, err)
	assert.Empty(t, opened.Notice)
}

func TestOpen_OtherPersonalBotIsWrittenAndTellsNoOrganization(t *testing.T) {
	r := newRig(t)
	opened, err := open(t, r, "owner", "helper", botaccess.TargetChat)
	require.NoError(t, err)
	assert.Empty(t, opened.Notice)
	record, err := r.svc.Record(t.Context(), "helper")
	require.NoError(t, err)
	require.Len(t, record, 1, "every open of another bot is written to its record")
	assert.Equal(t, botaccess.Local, record[0].Delivery)
	assert.Empty(t, r.tracer.told, "a bot of no organization has none to tell")
}

func TestOpen_EveryOpenIsWrittenAndAnOpenGoingOnIsToldOnce(t *testing.T) {
	r := newRig(t)
	for _, at := range []time.Duration{0, time.Second, botaccess.Window - time.Second} {
		*r.now = start.Add(at)
		_, err := open(t, r, "owner", "orgbot", botaccess.TargetChat)
		require.NoError(t, err)
	}
	record, _ := r.svc.Record(t.Context(), "orgbot")
	assert.Len(t, record, 3, "the record here is written for every open")
	assert.Len(t, r.tracer.told, 1, "the organization is told of the open that goes on once")

	*r.now = start.Add(botaccess.Window)
	_, err := open(t, r, "owner", "orgbot", botaccess.TargetChat)
	require.NoError(t, err)
	assert.Len(t, r.tracer.told, 2, "an open after the window is told again")

	_, err = open(t, r, "owner", "orgbot", botaccess.TargetMailbox)
	require.NoError(t, err)
	assert.Len(t, r.tracer.told, 3, "another target is told")
	record, _ = r.svc.Record(t.Context(), "orgbot")
	assert.Len(t, record, 5)
}

func TestFlush_TellsWhatWasWaitingAfterTheBackoff(t *testing.T) {
	r := newRig(t)
	r.tracer.down["orgbot"] = true
	_, err := open(t, r, "owner", "orgbot", botaccess.TargetMailbox)
	require.NoError(t, err, "the open stands while garam.sh does not answer")
	record, _ := r.svc.Record(t.Context(), "orgbot")
	require.Len(t, record, 1)
	assert.Equal(t, botaccess.Waiting, record[0].Delivery)
	q, err := r.svc.Queue(t.Context(), "orgbot")
	require.NoError(t, err)
	assert.Equal(t, 1, q.Waiting)
	assert.Equal(t, 1, q.Failures, "the failure is kept where the bot's status reads it")
	assert.Equal(t, start, q.Since)
	assert.Equal(t, start.Add(30*time.Second), q.Next)
	assert.Contains(t, q.Error, "does not answer")

	*r.now = start.Add(10 * time.Second)
	assert.NoError(t, r.svc.Flush(t.Context()), "not due: no try, no failure")
	q, _ = r.svc.Queue(t.Context(), "orgbot")
	assert.Equal(t, 1, q.Failures)

	*r.now = start.Add(30 * time.Second)
	assert.Error(t, r.svc.Flush(t.Context()), "due and still down")
	q, _ = r.svc.Queue(t.Context(), "orgbot")
	assert.Equal(t, 2, q.Failures)
	assert.Equal(t, start, q.Since, "since the first failure")
	assert.Equal(t, start.Add(30*time.Second+time.Minute), q.Next, "the wait doubles")

	r.tracer.down["orgbot"] = false
	*r.now = start.Add(48 * time.Hour)
	require.NoError(t, r.svc.Flush(t.Context()), "an entry is never dropped for its age")
	require.Len(t, r.tracer.told, 1)
	q, _ = r.svc.Queue(t.Context(), "orgbot")
	assert.Equal(t, botaccess.Queue{}, q, "nothing waits and nothing fails")

	require.NoError(t, r.svc.Flush(t.Context()))
	assert.Len(t, r.tracer.told, 1, "told once")
}

func TestFlush_AnOrganizationDownHoldsBackNoOther(t *testing.T) {
	r := newRig(t)
	r.tracer.down["orgbot"] = true
	_, err := open(t, r, "owner", "orgbot", botaccess.TargetChat)
	require.NoError(t, err)
	r.tracer.down["otherbot"] = true
	_, err = open(t, r, "owner", "otherbot", botaccess.TargetChat)
	require.NoError(t, err)
	r.tracer.down["otherbot"] = false
	*r.now = start.Add(time.Hour)

	assert.Error(t, r.svc.Flush(t.Context()), "acme's still fails")
	require.Len(t, r.tracer.told, 1)
	assert.Equal(t, "otherbot", r.tracer.told[0].Bot, "globex was told though acme's entry is older")
}

func TestFlush_AnEndedRegistrationLeavesItsEntriesAndBlocksNoOther(t *testing.T) {
	r := newRig(t)
	r.tracer.down["orgbot"] = true
	_, err := open(t, r, "owner", "orgbot", botaccess.TargetChat)
	require.NoError(t, err)
	// orgbot's registration ends before its entry is told.
	r.tracer.ended["orgbot"] = true
	r.tracer.down["otherbot"] = true
	_, err = open(t, r, "owner", "otherbot", botaccess.TargetChat)
	require.NoError(t, err)
	r.tracer.down["otherbot"] = false
	*r.now = start.Add(time.Hour)

	require.NoError(t, r.svc.Flush(t.Context()))
	require.Len(t, r.tracer.told, 1)
	assert.Equal(t, "otherbot", r.tracer.told[0].Bot)
	record, _ := r.svc.Record(t.Context(), "orgbot")
	require.Len(t, record, 1)
	assert.Equal(t, botaccess.Left, record[0].Delivery, "kept in the record and marked as not told")
	q, _ := r.svc.Queue(t.Context(), "orgbot")
	assert.Equal(t, botaccess.Queue{}, q, "no failure is left to show for a bot that is gone")
}

func TestFlush_AnOrganizationThatNeverAnswersHoldsBackNoOtherAndNoOpen(t *testing.T) {
	r := newRig(t)
	r.tracer.hangs["orgbot"] = true
	hung, release := context.WithCancel(t.Context())
	defer release()
	wrote := make(chan error, 1)
	go func() {
		_, err := r.svc.Open(hung, botaccess.Request{Actor: "owner", Bot: "orgbot", Target: botaccess.TargetChat})
		wrote <- err
	}()
	require.Equal(t, "orgbot", <-r.tracer.entered, "the send to acme is under way and does not answer")

	_, err := open(t, r, "owner", "otherbot", botaccess.TargetChat)
	require.NoError(t, err)
	_, err = open(t, r, "owner", "orgbot", botaccess.TargetMailbox)
	require.NoError(t, err, "an open of the bot whose send hangs is not held either")
	r.tracer.mu.Lock()
	told := slices.Clone(r.tracer.told)
	r.tracer.mu.Unlock()
	require.Len(t, told, 1)
	assert.Equal(t, "otherbot", told[0].Bot, "globex was told while acme's send hangs")

	release()
	require.NoError(t, <-wrote, "the open stands, and the hung send ends with its context")
}

func TestOpen_AFullQueueFoldsARepeatedOpenAndDropsNothing(t *testing.T) {
	r := newRig(t)
	r.tracer.down["orgbot"] = true
	for range botaccess.MaxWaiting {
		_, err := open(t, r, "owner", "orgbot", botaccess.TargetChat)
		require.NoError(t, err)
	}
	q, err := r.svc.Queue(t.Context(), "orgbot")
	require.NoError(t, err)
	assert.Equal(t, botaccess.MaxWaiting, q.Waiting)
	assert.True(t, q.Full, "the status says the queue is full")

	_, err = open(t, r, "owner", "orgbot", botaccess.TargetChat)
	require.NoError(t, err)
	q, _ = r.svc.Queue(t.Context(), "orgbot")
	assert.Equal(t, botaccess.MaxWaiting, q.Waiting, "the repeated open is folded into the waiting entry")
	record, err := r.svc.Record(t.Context(), "orgbot")
	require.NoError(t, err)
	assert.Equal(t, 2, record[0].Opens, "and counted")

	_, err = open(t, r, "personal", "orgbot", botaccess.TargetMailbox)
	require.NoError(t, err)
	q, _ = r.svc.Queue(t.Context(), "orgbot")
	assert.Equal(t, botaccess.MaxWaiting+1, q.Waiting, "an open that is no repeat is still written, never dropped")

	*r.now = start.Add(botaccess.Window + time.Minute)
	_, err = open(t, r, "owner", "orgbot", botaccess.TargetChat)
	require.NoError(t, err)
	q, _ = r.svc.Queue(t.Context(), "orgbot")
	assert.Equal(t, botaccess.MaxWaiting+2, q.Waiting, "an open past the window is a new entry")
}
