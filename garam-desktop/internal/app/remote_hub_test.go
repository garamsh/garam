package app_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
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
	for _, one := range bots.Bots {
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

	// One bot without isolation is told of no more, and the others still are.
	h.daemon.DeveloperMode, h.daemon.Unisolated = true, []string{"noah"}
	assert.Equal(t, []string{"mira online"}, h.shown(t))
	h.daemon.DeveloperMode, h.daemon.Unisolated = false, nil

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
	assert.Empty(t, bots.Bots)
}

// The owner's words from another device are their own chat, once.
func TestRemoteHub_WritesTheOwnersOwnWordsOnce(t *testing.T) {
	h := newRemoteHub(t)
	words := remote.Words{Message: "DRAWN", Chat: "mira", Bot: "mira", Text: "hello"}
	require.NoError(t, h.Write(t.Context(), words))
	require.NoError(t, h.Write(t.Context(), words))
	require.NoError(t, h.Write(t.Context(), remote.Words{Message: "ANSWER", Chat: "mira", Bot: "mira", Text: "more", RepliesTo: "DRAWN"}))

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
	drawn, err := h.messages.Turn(t.Context(), "ANSWER")
	require.NoError(t, err)
	assert.Equal(t, message.MarkAway, drawn.Marks)
	assert.NoError(t, h.Write(t.Context(), remote.Words{Message: "LATER", Chat: "mira", Bot: "mira", Text: "still"}))
	assert.Error(t, h.Write(t.Context(), remote.Words{Message: "X", Chat: "nobody", Bot: "nobody", Text: "x"}))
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
	unread := map[string][]string{}
	for _, one := range chats {
		unread[one.Bot] = one.Unread
	}
	assert.Equal(t, map[string][]string{"mira": {"M3"}, "noah": {"N1"}}, unread)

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

// What has had a bot shown without a break is the daemon's run and the
// seats it left, and nothing where the daemon does not say it.
func TestRemoteHub_NamesTheRunOfEachBot(t *testing.T) {
	h := newRemoteHub(t)
	since := time.UnixMilli(1000).UTC()
	left := since.Add(time.Hour)
	h.daemon.Run, h.daemon.Since = "run-1", since
	h.registered.all = []registeredbot.Registration{
		{ID: "r2", Bot: "noah", State: registeredbot.StateEnded, EndedAt: since.Add(-time.Hour)},
		{ID: "r1", Bot: "noah", State: registeredbot.StateEnded, EndedAt: left},
	}
	bots := func() map[string]remote.Bot {
		shown, err := h.Shown(t.Context())
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"mira", "noah"}, shown.All)
		all := map[string]remote.Bot{}
		for _, one := range shown.Bots {
			all[one.ID] = one
		}
		return all
	}
	all := bots()
	assert.Equal(t, []any{"run-1", since.Add(time.Second)}, []any{all["mira"].Run, all["mira"].Since})
	assert.Equal(t, []any{"run-1 r1 r2", left}, []any{all["noah"].Run, all["noah"].Since})
	h.registered.all[1].EndedAt = time.Time{}
	assert.Zero(t, bots()["noah"].Since, "it is not known when it left")
	h.registered.all[1].State = registeredbot.StateActive
	assert.NotContains(t, bots(), "noah")
	h.daemon.Run = ""
	assert.Empty(t, bots()["mira"].Run)
}

// Work is what the owner asked in the chat, and none that another bot
// did.
func TestRemoteHub_ToldOfTheWorkOfTheOwnersChatAlone(t *testing.T) {
	h := newRemoteHub(t)
	for _, sender := range []string{"owner", "noah"} {
		_, err := h.db.Exec("DELETE FROM tasks")
		require.NoError(t, err)
		_, err = h.db.Exec("INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state) VALUES (?1, 'chat', ?1, 'mira', 'x', 1, 'sent')", sender)
		require.NoError(t, err)
		_, err = h.db.Exec("INSERT INTO tasks (message, bot, state) VALUES (?, 'mira', 'given')", sender)
		require.NoError(t, err)
		shown, err := h.Shown(t.Context())
		require.NoError(t, err)
		assert.EqualValues(t, map[string]int{"owner": 1, "noah": 2}[sender], shown.Place)
		works := map[string][]remote.ChatMessage{"owner": {{Chat: "mira", Message: "owner"}}}
		assert.Equal(t, works[sender], shown.Bots[0].Works)
	}
}

// [safety] Words go into the chat they name, and into none where that
// is not a chat of their bot's.
func TestRemoteHub_WritesIntoTheChatNamedAlone(t *testing.T) {
	h := newRemoteHub(t)
	_, err := h.db.Exec("INSERT INTO chats (id, bot, first, created_at) VALUES ('second', 'mira', 0, 1)")
	require.NoError(t, err)
	shown, err := h.Shown(t.Context())
	require.NoError(t, err)
	assert.Subset(t, shown.Chats, []remote.ChatRef{{ID: "mira", Bot: "mira"}, {ID: "second", Bot: "mira"}})
	for _, chat := range []string{"another", "noah", ""} {
		err := h.Write(t.Context(), remote.Words{Message: "W-" + chat, Chat: chat, Bot: "mira", Text: "hello"})
		assert.ErrorIs(t, err, remote.ErrNoBot, "%q", chat)
	}
	var sent int
	require.NoError(t, h.db.QueryRow("SELECT count(*) FROM messages").Scan(&sent))
	assert.Zero(t, sent)

	require.NoError(t, h.Write(t.Context(), remote.Words{Message: "W", Chat: "second", Bot: "mira", Text: "hello"}))

	in := func(chat string) []string {
		found, err := h.Messages(t.Context(), chat, []string{"W"})
		require.NoError(t, err)
		var ids []string
		for _, one := range found {
			ids = append(ids, one.ID)
		}
		return ids
	}
	assert.Equal(t, []string{"W"}, in("second"))
	assert.Empty(t, in("mira"))
	chats, err := h.Conversations(t.Context())
	require.NoError(t, err)
	require.Len(t, chats, 1)
	assert.Equal(t, []string{"second", "mira"}, []string{chats[0].Chat, chats[0].Bot})
	assert.Empty(t, chats[0].Name, "a title read from the words has no time to be told by")
	assert.Zero(t, chats[0].NamedAt)

	for by, name := range map[string]string{"message": "hello", "owner": "greetings"} {
		_, err = h.db.Exec("UPDATE chats SET name = ?, named_by = ? WHERE id = 'second'", name, by)
		require.NoError(t, err)
		chats, err = h.Conversations(t.Context())
		require.NoError(t, err)
		require.Len(t, chats, 1)
		assert.Equal(t, name, chats[0].Name, "named by %s", by)
		assert.NotZero(t, chats[0].NamedAt, "without it no device is told the name")
	}
}

// Each chat of a bot has its own unread, and reading one leaves the other's.
func TestRemoteHub_CountsWhatIsUnreadByChat(t *testing.T) {
	h := newRemoteHub(t)
	_, err := h.db.Exec("INSERT INTO chats (id, bot, first, created_at) VALUES ('mira', 'mira', 1, 1), ('second', 'mira', 0, 2)")
	require.NoError(t, err)
	for i, one := range []struct{ id, chat string }{{"M1", "mira"}, {"S1", "second"}} {
		_, err := h.db.ExecContext(t.Context(),
			"INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state, chat) VALUES (?, 'chat', 'mira', 'owner', ?, ?, 'sent', ?)",
			one.id, "said "+one.id, i+1, one.chat)
		require.NoError(t, err)
	}
	unread := func() map[string][]string {
		chats, err := h.Conversations(t.Context())
		require.NoError(t, err)
		by := map[string][]string{}
		for _, one := range chats {
			by[one.Chat] = one.Unread
		}
		return by
	}
	assert.Equal(t, map[string][]string{"mira": {"M1"}, "second": {"S1"}}, unread())

	said, err := h.Messages(t.Context(), "second", []string{"S1"})
	require.NoError(t, err)
	require.Len(t, said, 1)
	require.NoError(t, h.MarkRead(t.Context(), "second", said[0].Place))
	assert.Equal(t, map[string][]string{"mira": {"M1"}, "second": nil}, unread())
}

// Words from another device are marked, and a bot the devices are not shown
// is one that nothing marked so reaches.
func TestKeptHere_IsOfTheBotsNotShown(t *testing.T) {
	h := newRemoteHub(t)
	standing := map[string]permission.Standing{"mira": permission.StandingNone, "noah": permission.StandingNone}
	kept := app.KeptHere(func(_ context.Context, bot string) (permission.Standing, string, error) {
		return standing[bot], "", nil
	}, h.daemon)
	agree := func(want map[string]bool) {
		t.Helper()
		shown, err := h.Shown(t.Context())
		require.NoError(t, err)
		for bot, is := range want {
			got, err := kept(t.Context(), bot)
			require.NoError(t, err)
			assert.Equal(t, is, got, bot)
			assert.Equal(t, is, !slices.ContainsFunc(shown.Bots, func(b remote.Bot) bool { return b.ID == bot }), "%s is shown", bot)
		}
	}
	agree(map[string]bool{"mira": false, "noah": false})
	h.registered.all = []registeredbot.Registration{{Bot: "noah", State: registeredbot.StateActive}}
	standing["noah"] = permission.StandingActive
	agree(map[string]bool{"mira": false, "noah": true})
	h.registered.all[0].State, standing["noah"] = registeredbot.StateEnded, permission.StandingLeft
	agree(map[string]bool{"mira": false, "noah": false})
	h.daemon.DeveloperMode, h.daemon.Unisolated = true, []string{"noah"}
	agree(map[string]bool{"mira": false, "noah": true})
	h.daemon.Unisolated = nil
	agree(map[string]bool{"mira": true, "noah": true})

	h.daemon.DeveloperMode, h.daemon.DeveloperModeKnown = false, false
	_, err := kept(t.Context(), "mira")
	require.Error(t, err)
	h.daemon.DeveloperModeKnown, h.daemon.err = true, errorx.New(errorx.KindUnavailable, "away")
	_, err = kept(t.Context(), "mira")
	require.Error(t, err)
	_, err = app.KeptHere(func(context.Context, string) (permission.Standing, string, error) {
		return permission.StandingNone, "", nil
	}, nil)(t.Context(), "mira")
	require.Error(t, err, "a PC with no daemon")
}

func TestRemoteHub_KnowsWhichChainsGoOn(t *testing.T) {
	h := newRemoteHub(t)
	for _, one := range [][2]string{{"M1", "M1"}, {"M2", "GONE"}} {
		_, err := h.db.Exec("INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state, chain) VALUES (?, 'chat', 'owner', 'mira', 'x', 1, 'sent', ?)", one[0], one[1])
		require.NoError(t, err)
	}
	chains, err := h.Chains(t.Context(), []string{"M1", "GONE", "OVER"})
	require.NoError(t, err)
	assert.Equal(t, []string{"M1", "GONE"}, chains)
}

// A work is told as the hub has it, and one that ended changes its
// message for a device that was away.
func TestRemoteHub_TellsTheWorksOfAChat(t *testing.T) {
	h := newRemoteHub(t)
	require.NoError(t, h.Write(t.Context(), remote.Words{Message: "ASK", Chat: "mira", Bot: "mira", Text: "build"}))
	before, err := h.LastChange(t.Context())
	require.NoError(t, err)
	_, through, _, err := h.Changes(t.Context(), "mira", 0, 100)
	require.NoError(t, err)

	works, err := h.Works(t.Context())
	require.NoError(t, err)
	require.Len(t, works, 1)
	assert.Equal(t, "ASK", works[0].Message)
	assert.Equal(t, remote.WorkWaiting, works[0].State)
	assert.True(t, works[0].InHand())
	of, err := h.WorksOf(t.Context(), []string{"ASK", "none"})
	require.NoError(t, err)
	require.Len(t, of, 1)
	assert.Equal(t, "mira", of[0].Bot)

	_, err = h.db.Exec("UPDATE tasks SET state = 'done', ended_at = ? WHERE message = 'ASK'", time.Now().UnixMilli())
	require.NoError(t, err)
	after, err := h.LastChange(t.Context())
	require.NoError(t, err)
	assert.Greater(t, after, before)
	changes, _, _, err := h.Changes(t.Context(), "mira", through, 100)
	require.NoError(t, err)
	require.NotEmpty(t, changes)
	for _, one := range changes {
		assert.Equal(t, "ASK", one.Message)
		assert.NotZero(t, one.Place)
		assert.False(t, one.At.IsZero())
	}
	works, err = h.WorksOf(t.Context(), []string{"ASK"})
	require.NoError(t, err)
	require.Len(t, works, 1)
	assert.False(t, works[0].InHand())
	assert.ErrorIs(t, h.Stop(t.Context(), "ASK"), remote.ErrWorkEnded)

	// The chat's workers are stopped though the turn has ended.
	var stopped []string
	h.WithWorkers(func(_ context.Context, bot, chat string) error {
		stopped = append(stopped, bot+" "+chat)
		return nil
	})
	assert.ErrorIs(t, h.Stop(t.Context(), "ASK"), remote.ErrWorkEnded)
	assert.Equal(t, []string{"mira mira"}, stopped)
	// Of a turn in a further chat, that chat's workers alone are stopped.
	_, err = h.db.Exec("INSERT INTO chats (id, bot, first, created_at) VALUES ('second', 'mira', 0, 1)")
	require.NoError(t, err)
	_, err = h.db.Exec("UPDATE messages SET chat = 'second' WHERE id = 'ASK'")
	require.NoError(t, err)
	stopped = nil
	assert.ErrorIs(t, h.Stop(t.Context(), "ASK"), remote.ErrWorkEnded)
	assert.Equal(t, []string{"mira second"}, stopped)
	off := errors.New("the daemon is off")
	h.WithWorkers(func(context.Context, string, string) error { return off })
	assert.ErrorIs(t, h.Stop(t.Context(), "ASK"), off, "a worker that was not stopped is said")
}

// A bot that works in two of its chats has a work of each.
func TestRemoteHub_TellsTheWorkOfEachChat(t *testing.T) {
	h := newRemoteHub(t)
	_, err := h.db.Exec("INSERT INTO chats (id, bot, first, created_at) VALUES ('mira', 'mira', 1, 1), ('second', 'mira', 0, 2)")
	require.NoError(t, err)
	for i, one := range []struct{ id, chat, lane, state string }{
		{"A", "mira", "mira", "given"}, {"B", "second", "mira-2", "given"}, {"C", "second", "mira-2", "pending"},
	} {
		_, err := h.db.ExecContext(t.Context(), "INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state, chat) VALUES (?, 'chat', 'owner', 'mira', 'x', ?, 'sent', ?)",
			one.id, i+1, one.chat)
		require.NoError(t, err)
		_, err = h.db.ExecContext(t.Context(), "INSERT INTO tasks (message, bot, state, lane) VALUES (?, 'mira', ?, ?)", one.id, one.state, one.lane)
		require.NoError(t, err)
	}

	shown, err := h.Shown(t.Context())

	require.NoError(t, err)
	assert.ElementsMatch(t, []remote.ChatMessage{{Chat: "mira", Message: "A"}, {Chat: "second", Message: "B"}}, shown.Bots[0].Works)
	works, err := h.WorksOf(t.Context(), []string{"A", "B"})
	require.NoError(t, err)
	chats := map[string]string{}
	for _, one := range works {
		chats[one.Message] = one.Chat
	}
	assert.Equal(t, map[string]string{"A": "mira", "B": "second"}, chats)
}

// A Mac whose Linux is not set up has no daemon to answer: the devices
// are told of no bot, and no name of one is left out of what is
// withheld.
func TestRemoteHub_TellsOfNoBotAndAsksNoDaemonWhereThePCHoldsNone(t *testing.T) {
	h := newRemoteHub(t)
	h.daemon.err = errorx.New(errorx.KindUnavailable, "away")
	none := true
	h.WithoutBots(func() bool { return none })

	told, err := h.Shown(t.Context())

	require.NoError(t, err)
	assert.Empty(t, told.Bots)
	assert.Empty(t, told.Chats)
	assert.Equal(t, []string{"mira", "noah"}, told.All)
	assert.Equal(t, map[string]string{"mira": "mira", "noah": "noah"}, told.Names)

	// A Linux that is set up and does not answer withdraws nothing.
	none = false
	_, err = h.Shown(t.Context())
	assert.ErrorIs(t, err, h.daemon.err)
	h.daemon.err = nil
	assert.Equal(t, []string{"mira online", "noah online"}, h.shown(t))
}
