package botaccess_test

import (
	"context"
	"errors"
	"path/filepath"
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
// and which organizations each bot is shown to.
type principals struct {
	registered map[string]string
	showing    map[string][]string
}

func (p principals) Registered(_ context.Context, bot string) (string, bool, error) {
	org, ok := p.registered[bot]
	return org, ok, nil
}

func (p principals) Showing(_ context.Context, bot string) ([]string, error) {
	return p.showing[bot], nil
}

// tracer records what the organization was told, and fails while down.
type tracer struct {
	down bool
	told []botaccess.Entry
}

func (t *tracer) Trace(_ context.Context, e botaccess.Entry) error {
	if t.down {
		return errors.New("garam.sh does not answer")
	}
	t.told = append(t.told, e)
	return nil
}

type rig struct {
	svc    botaccess.Service
	tracer *tracer
	now    *time.Time
}

func newRig(t *testing.T) rig {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA foreign_keys = OFF")
	require.NoError(t, err)
	now := start
	tr := &tracer{}
	p := principals{
		registered: map[string]string{"orgbot": "acme", "otherbot": "globex"},
		showing:    map[string][]string{"helper": {"globex"}},
	}
	return rig{
		svc:    botaccess.NewService(botaccesssqlite.New(db), p, tr, func() time.Time { return now }),
		tracer: tr, now: &now,
	}
}

func TestOpen_Denied(t *testing.T) {
	r := newRig(t)
	for _, target := range []botaccess.Target{botaccess.TargetMailbox, botaccess.TargetChat, botaccess.TargetWorkspace} {
		for _, bot := range []string{"owner", "helper", "otherbot"} {
			_, err := r.svc.Open(t.Context(), botaccess.Request{Actor: "orgbot", Bot: bot, Target: target})
			assert.ErrorIs(t, err, botaccess.ErrDenied, "a registered bot opens %s of %s", target, bot)
		}
	}
	assert.Empty(t, r.tracer.told)
	record, err := r.svc.Record(t.Context(), "helper")
	require.NoError(t, err)
	assert.Empty(t, record, "a refused open writes nothing")
}

func TestOpen_OwnWritesNothing(t *testing.T) {
	r := newRig(t)
	opened, err := r.svc.Open(t.Context(), botaccess.Request{Actor: "orgbot", Bot: "orgbot", Target: botaccess.TargetMailbox})
	require.NoError(t, err)
	assert.Empty(t, opened.Notice)
	record, err := r.svc.Record(t.Context(), "orgbot")
	require.NoError(t, err)
	assert.Empty(t, record)
}

func TestOpen_OwnerOfRegisteredBotIsWrittenAndTold(t *testing.T) {
	r := newRig(t)
	opened, err := r.svc.Open(t.Context(), botaccess.Request{Actor: "owner", Bot: "orgbot", Target: botaccess.TargetMailbox})
	require.NoError(t, err)
	assert.Empty(t, opened.Notice, "the owner is shown no notice")

	record, err := r.svc.Record(t.Context(), "orgbot")
	require.NoError(t, err)
	require.Len(t, record, 1)
	assert.Equal(t, botaccess.SubjectOwner, record[0].Subject)
	assert.Equal(t, botaccess.TargetMailbox, record[0].Target)
	assert.Equal(t, start, record[0].OpenedAt)
	assert.False(t, record[0].Sent.IsZero(), "told")
	require.Len(t, r.tracer.told, 1)
	assert.Equal(t, "orgbot", r.tracer.told[0].Bot)
}

func TestOpen_PersonalBotChatsWithRegisteredBotOfAnotherOrganization(t *testing.T) {
	r := newRig(t)
	opened, err := r.svc.Open(t.Context(), botaccess.Request{Actor: "helper", Bot: "orgbot", Target: botaccess.TargetChat})
	require.NoError(t, err)
	assert.Equal(t, "acme", opened.Notice, "the helper is shown to globex, so acme's bot is another organization's")
	require.Len(t, r.tracer.told, 1)
	assert.Equal(t, botaccess.SubjectPersonalBot, r.tracer.told[0].Subject)

	// A bot of the organization the personal bot is shown to is no other.
	opened, err = r.svc.Open(t.Context(), botaccess.Request{Actor: "helper", Bot: "otherbot", Target: botaccess.TargetChat})
	require.NoError(t, err)
	assert.Empty(t, opened.Notice)
}

func TestOpen_OtherPersonalBotIsWrittenAndTellsNoOrganization(t *testing.T) {
	r := newRig(t)
	opened, err := r.svc.Open(t.Context(), botaccess.Request{Actor: "owner", Bot: "helper", Target: botaccess.TargetChat})
	require.NoError(t, err)
	assert.Empty(t, opened.Notice)
	record, err := r.svc.Record(t.Context(), "helper")
	require.NoError(t, err)
	require.Len(t, record, 1, "every open of another bot is written to its record")
	assert.Empty(t, r.tracer.told, "a bot of no organization has none to tell")
}

func TestOpen_WorkspaceIsWrittenButNotTold(t *testing.T) {
	r := newRig(t)
	_, err := r.svc.Open(t.Context(), botaccess.Request{Actor: "owner", Bot: "orgbot", Target: botaccess.TargetWorkspace})
	require.NoError(t, err)
	record, err := r.svc.Record(t.Context(), "orgbot")
	require.NoError(t, err)
	require.Len(t, record, 1)
	assert.Empty(t, r.tracer.told, "the organization's record holds mailbox and chat")
}

func TestOpen_GoingOnIsOneEntry(t *testing.T) {
	r := newRig(t)
	req := botaccess.Request{Actor: "owner", Bot: "orgbot", Target: botaccess.TargetChat}
	_, err := r.svc.Open(t.Context(), req)
	require.NoError(t, err)
	*r.now = start.Add(botaccess.Window - time.Second)
	_, err = r.svc.Open(t.Context(), req)
	require.NoError(t, err)
	record, _ := r.svc.Record(t.Context(), "orgbot")
	assert.Len(t, record, 1)

	*r.now = start.Add(botaccess.Window)
	_, err = r.svc.Open(t.Context(), req)
	require.NoError(t, err)
	record, _ = r.svc.Record(t.Context(), "orgbot")
	assert.Len(t, record, 2, "an open after the window is another")

	other := req
	other.Target = botaccess.TargetMailbox
	_, err = r.svc.Open(t.Context(), other)
	require.NoError(t, err)
	record, _ = r.svc.Record(t.Context(), "orgbot")
	assert.Len(t, record, 3, "another target is another entry")
}

func TestFlush_TellsWhatWasWaiting(t *testing.T) {
	r := newRig(t)
	r.tracer.down = true
	_, err := r.svc.Open(t.Context(), botaccess.Request{Actor: "owner", Bot: "orgbot", Target: botaccess.TargetMailbox})
	require.NoError(t, err, "the open stands while garam.sh does not answer")
	record, _ := r.svc.Record(t.Context(), "orgbot")
	require.Len(t, record, 1)
	assert.True(t, record[0].Sent.IsZero())
	assert.Error(t, r.svc.Flush(t.Context()), "still down")

	r.tracer.down = false
	require.NoError(t, r.svc.Flush(t.Context()))
	require.Len(t, r.tracer.told, 1)
	record, _ = r.svc.Record(t.Context(), "orgbot")
	assert.False(t, record[0].Sent.IsZero())

	require.NoError(t, r.svc.Flush(t.Context()))
	assert.Len(t, r.tracer.told, 1, "told once")
}
