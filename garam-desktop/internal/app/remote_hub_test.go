package app_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
)

// isolating is a daemon that says how it runs the bots.
type isolating struct {
	place.DaemonStatus
	err error
}

func (d *isolating) Daemon(context.Context) (place.DaemonStatus, error) { return d.DaemonStatus, d.err }

type registrations struct {
	registeredbot.Service
	all []registeredbot.Registration
	err error
}

func (r *registrations) List(context.Context) ([]registeredbot.Registration, error) {
	return r.all, r.err
}

type fitting struct{ message.Bots }

func (fitting) Fits(string) bool { return true }

type remoteHub struct {
	*app.RemoteHub
	db         *sql.DB
	daemon     *isolating
	registered *registrations
	messages   message.Service
}

func newRemoteHub(t *testing.T) remoteHub {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), nil)
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	for _, id := range []string{"mira", "noah"} {
		_, err := db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, '')", id, id)
		require.NoError(t, err)
	}
	kept := messagesqlite.New(db)
	h := remoteHub{
		db: db, daemon: &isolating{DaemonStatus: place.DaemonStatus{DeveloperModeKnown: true}}, registered: &registrations{},
		messages: message.NewService(kept, participants,
			permission.NewService(permissionsqlite.New(db), participants, kept, time.Now), fitting{}, time.Now),
	}
	h.RemoteHub = app.NewRemoteHub(participants, h.registered, h.daemon, h.messages, kept)
	return h
}

func (h remoteHub) shown(t *testing.T) []string {
	t.Helper()
	bots, err := h.Shown(t.Context())
	require.NoError(t, err)
	var names []string
	for _, one := range bots {
		names = append(names, one.ID+" "+one.State)
	}
	return names
}

func TestRemoteHub_ShowsOnlyBotsThatRunIsolatedAndAreThePersonsOwn(t *testing.T) {
	h := newRemoteHub(t)
	assert.Equal(t, []string{"mira online", "noah online"}, h.shown(t))

	h.daemon.DeveloperMode = true
	assert.Empty(t, h.shown(t))
	h.daemon.DeveloperMode = false

	h.registered.all = []registeredbot.Registration{{Bot: "noah", State: registeredbot.StateActive}}
	assert.Equal(t, []string{"mira online"}, h.shown(t))
	h.registered.all[0].State = registeredbot.StateEnded
	assert.Len(t, h.shown(t), 2)

	away := errorx.New(errorx.KindUnavailable, "away")
	h.registered.err = away
	_, err := h.Shown(t.Context())
	assert.ErrorIs(t, err, away)
	h.registered.err = nil
	h.daemon.err = away
	_, err = h.Shown(t.Context())
	assert.ErrorIs(t, err, away)
	h.daemon.err, h.daemon.DeveloperModeKnown = nil, false
	bots, err := h.Shown(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnavailable), "a daemon that does not say it")
	assert.Empty(t, bots)
}

// The owner's words from another device are their own chat, once.
func TestRemoteHub_WritesTheOwnersOwnWordsOnce(t *testing.T) {
	h := newRemoteHub(t)
	words := remote.Words{Message: "DRAWN", Bot: "mira", Text: "hello"}
	require.NoError(t, h.Write(t.Context(), words))
	require.NoError(t, h.Write(t.Context(), words))
	require.NoError(t, h.Write(t.Context(), remote.Words{Message: "ANSWER", Bot: "mira", Text: "more", RepliesTo: "DRAWN"}))

	said, err := h.messages.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	require.Len(t, said, 2)
	assert.Equal(t, "DRAWN", said[0].ID)
	assert.Equal(t, message.TaskPending, said[0].Task, "it wakes the bot")
	var own, byItself bool
	var chain string
	require.NoError(t, h.db.QueryRow("SELECT own, by_itself, chain FROM messages WHERE id = 'DRAWN'").Scan(&own, &byItself, &chain))
	assert.True(t, own)
	assert.False(t, byItself, "the owner said it")
	assert.Equal(t, "DRAWN", chain)

	// The owner's stop switch holds what starts by itself alone.
	require.NoError(t, h.messages.SetStopSwitch(t.Context(), true))
	assert.NoError(t, h.Write(t.Context(), remote.Words{Message: "LATER", Bot: "mira", Text: "still"}))
	assert.Error(t, h.Write(t.Context(), remote.Words{Message: "X", Bot: "nobody", Text: "x"}))
}

func TestRemoteHub_ReadsTheChatByItsNumbers(t *testing.T) {
	h := newRemoteHub(t)
	for i, one := range []struct{ id, sender, recipient, state string }{
		{"M1", "owner", "mira", "sent"}, {"N1", "noah", "owner", "sent"}, {"M2", "mira", "owner", "sent"},
		{"M3", "mira", "owner", "sent"}, {"B1", "mira", "noah", "sent"},
	} {
		_, err := h.db.ExecContext(t.Context(), "INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state) VALUES (?, 'chat', ?, ?, ?, ?, ?)",
			one.id, one.sender, one.recipient, "said "+one.id, i+1, one.state)
		require.NoError(t, err)
	}
	changes, through, more, err := h.Changes(t.Context(), "mira", 0, 2)
	require.NoError(t, err)
	assert.True(t, more)
	require.Len(t, changes, 2)
	assert.Equal(t, "M1", changes[0].Message)
	assert.Equal(t, "M2", changes[1].Message)
	assert.Greater(t, changes[1].Place, changes[0].Place)
	assert.Equal(t, changes[1].Number, through)
	rest, _, more, err := h.Changes(t.Context(), "mira", through, 2)
	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, rest, 1)

	said, err := h.Messages(t.Context(), "mira", []string{"M1", "M2", "N1", "B1", "none"})
	require.NoError(t, err)
	require.Len(t, said, 2, "of this chat alone")
	assert.True(t, said[0].FromOwner)
	assert.False(t, said[1].FromOwner)
	assert.Equal(t, "said M2", said[1].Text)
	assert.False(t, said[1].Read)

	require.NoError(t, h.MarkRead(t.Context(), "mira", said[1].Place))
	said, err = h.Messages(t.Context(), "mira", []string{"M2", "M3"})
	require.NoError(t, err)
	assert.True(t, said[0].Read)
	assert.False(t, said[1].Read, "it came after the place")

	chats, err := h.Conversations(t.Context())
	require.NoError(t, err)
	require.Len(t, chats, 2)
	unread := map[string]int{}
	for _, one := range chats {
		unread[one.Bot] = one.Unread
	}
	assert.Equal(t, map[string]int{"mira": 1, "noah": 1}, unread)

	_, err = h.db.Exec("DELETE FROM messages WHERE id = 'M3'")
	require.NoError(t, err)
	gone, _, _, err := h.Changes(t.Context(), "mira", through, 10)
	require.NoError(t, err)
	var ids []string
	for _, one := range gone {
		if one.Gone {
			ids = append(ids, one.Message)
		}
	}
	assert.Equal(t, []string{"M3"}, ids)
}
