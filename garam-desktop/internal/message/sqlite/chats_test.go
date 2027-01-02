package sqlite_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	asksqlite "github.com/garamsh/garam/garam-desktop/internal/ask/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/card"
)

// chats is a hub database in which the bot mira has a first chat and a
// second one, "second", that runs as the Bot mira-2.
type chats struct {
	t    *testing.T
	db   *sql.DB
	repo *messagesqlite.Repository
}

func newChats(t *testing.T) chats {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES
		('owner', 'person', 'Ada', ''), ('mira', 'bot', 'mira', 'x'), ('juno', 'bot', 'juno', 'x');
		INSERT INTO chats (id, bot, first, side_bot, created_at) VALUES ('second', 'mira', 0, 'mira-2', 1)`)
	require.NoError(t, err)
	return chats{t: t, db: db, repo: messagesqlite.New(db)}
}

// says keeps m, sent now, with a task for bot unless bot is empty.
func (c chats) says(id, sender, recipient, chat, bot string) {
	c.t.Helper()
	require.NoError(c.t, c.repo.Add(c.t.Context(), message.Message{
		ID: id, Kind: message.KindChat, Sender: sender, Recipient: recipient, Chat: chat, Body: id,
		SentAt: time.Now(), State: message.StateSent, Own: sender == "owner", Chain: id,
	}, bot))
}

func (c chats) conversation(chat string) []string {
	c.t.Helper()
	entries, err := c.repo.Conversation(c.t.Context(), "owner", chat)
	require.NoError(c.t, err)
	ids := []string{}
	for _, e := range entries {
		ids = append(ids, e.ID)
	}
	return ids
}

func TestRepository_KeepsEachChatsMessagesApart(t *testing.T) {
	c := newChats(t)
	c.says("a1", "owner", "mira", "", "mira")
	c.says("b1", "owner", "mira", "second", "mira")

	assert.Equal(t, []string{"a1"}, c.conversation("mira"))
	assert.Equal(t, []string{"b1"}, c.conversation("second"))
	turns, err := c.repo.Turns(t.Context(), "mira", "b1", 10)
	require.NoError(t, err)
	assert.Empty(t, turns, "the first chat's words are no turn of another")
}

func TestRepository_RefusesAChatOfAnotherBot(t *testing.T) {
	c := newChats(t)

	err := c.repo.Add(t.Context(), message.Message{
		ID: "a1", Kind: message.KindChat, Sender: "owner", Recipient: "juno", Chat: "second", Body: "a",
		SentAt: time.Now(), State: message.StateSent,
	}, "juno")

	require.ErrorIs(t, err, message.ErrUnknownChat)
	assert.Empty(t, c.conversation("second"))
}

func TestRepository_PutsWhatAnswersIntoTheChatItAnswers(t *testing.T) {
	c := newChats(t)
	c.says("b1", "owner", "mira", "second", "mira")

	require.NoError(t, c.repo.Add(t.Context(), message.Message{
		ID: "b2", Kind: message.KindChat, Sender: "mira", Recipient: "owner", Turn: "b1", Body: "a",
		SentAt: time.Now(), State: message.StateSent,
	}, ""))
	_, err := c.repo.Finish(t.Context(), "b1", message.TaskDone, "", &message.Message{
		ID: "b3", Kind: message.KindMail, Sender: "mira", Recipient: "owner", Result: true, Body: "done",
		SentAt: time.Now(), State: message.StateSent,
	})
	require.NoError(t, err)

	assert.Equal(t, []string{"b1", "b2", "b3"}, c.conversation("second"))
	assert.Empty(t, c.conversation("mira"))
}

func TestRepository_GivesEachChatOneTaskAtATime(t *testing.T) {
	c := newChats(t)
	c.says("a1", "owner", "mira", "", "mira")
	c.says("a2", "owner", "mira", "", "mira")
	c.says("b1", "owner", "mira", "second", "mira")

	require.NoError(t, c.repo.Given(t.Context(), "a1"))
	require.NoError(t, c.repo.Given(t.Context(), "b1"))

	require.Error(t, c.repo.Given(t.Context(), "a2"))
	task, err := c.repo.Task(t.Context(), "b1")
	require.NoError(t, err)
	assert.Equal(t, [3]string{"mira", "mira-2", "second"}, [3]string{task.Bot, task.Lane, task.Message.Chat})
	works, err := c.repo.ChatWorks(t.Context(), "second")
	require.NoError(t, err)
	require.Len(t, works, 1)
	assert.Equal(t, [2]string{"b1", "second"}, [2]string{works[0].Message, works[0].Chat})
}

func TestRepository_ShowsTheLineOfGivenWorkInNoChat(t *testing.T) {
	c := newChats(t)

	c.says("work", "mira", "mira", "", "mira")

	assert.Empty(t, c.conversation("mira"))
	all, err := c.repo.Conversations(t.Context(), "owner")
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestRepository_KeepsUnreadAndArchivePerChat(t *testing.T) {
	c := newChats(t)
	c.says("a1", "mira", "owner", "", "")
	c.says("b1", "mira", "owner", "second", "")
	archived := true
	require.NoError(t, c.repo.SetChat(t.Context(), "mira", message.ChatChange{Archived: &archived}))
	require.NoError(t, c.repo.SetChat(t.Context(), "second", message.ChatChange{Archived: &archived}))

	c.says("b2", "mira", "owner", "second", "")
	require.NoError(t, c.repo.ReadChat(t.Context(), "owner", "mira"))

	all, err := c.repo.Conversations(t.Context(), "owner")
	require.NoError(t, err)
	got := map[string][2]any{}
	for _, one := range all {
		got[one.Chat] = [2]any{one.Unread, one.Archived}
	}
	assert.Equal(t, map[string][2]any{"mira": {0, true}, "second": {2, false}}, got)
}

func TestRepository_ReadsTheChangesOfOneChat(t *testing.T) {
	c := newChats(t)
	c.says("a1", "owner", "mira", "", "")
	c.says("b1", "owner", "mira", "second", "")

	page, err := c.repo.ChatChanges(t.Context(), "owner", "second", 0, 10)

	require.NoError(t, err)
	var got []string
	for _, change := range page.Changes {
		got = append(got, string(change.Kind)+" "+change.ID)
	}
	assert.True(t, slices.Contains(got, "message b1"), got)
	assert.False(t, slices.Contains(got, "message a1"), got)
}

func TestRepository_NamesEachChatsConversation(t *testing.T) {
	c := newChats(t)
	c.says("a1", "owner", "mira", "", "mira")
	c.says("b1", "owner", "mira", "second", "mira")

	first, err := c.repo.ChatConversation(t.Context(), "mira", "one")
	require.NoError(t, err)
	require.NoError(t, c.repo.TurnOf(t.Context(), "a1", first, false))
	second, err := c.repo.ChatConversation(t.Context(), "second", "two")
	require.NoError(t, err)
	again, err := c.repo.ChatConversation(t.Context(), "mira", "three")
	require.NoError(t, err)

	assert.Equal(t, [3]string{"one", "two", "one"}, [3]string{first, second, again})
}

func TestRepository_WithdrawsTheOpenQuestionOfItsChatAlone(t *testing.T) {
	c := newChats(t)
	c.says("a1", "owner", "mira", "", "mira")
	c.says("b1", "owner", "mira", "second", "mira")
	cards := asksqlite.New(c.db)
	for _, one := range [][2]string{{"c1", "a1"}, {"c2", "b1"}, {"c3", "b1"}} {
		require.NoError(t, cards.Add(t.Context(), ask.Row{
			Card: ask.Card{ID: one[0], Bot: "mira", Task: one[1], Kind: card.KindChoose,
				State: card.StateOpen, AskedAt: time.Now()},
			Effect: []byte("{}"),
		}, true))
	}

	states, in := map[string]card.State{}, map[string]string{}
	for _, id := range []string{"c1", "c2", "c3"} {
		row, err := cards.Get(t.Context(), id)
		require.NoError(t, err)
		states[id], in[id] = row.State, row.Chat
	}
	assert.Equal(t, map[string]string{"c1": "mira", "c2": "second", "c3": "second"}, in)
	assert.Equal(t, map[string]card.State{"c1": card.StateOpen, "c2": card.StateWithdrawn, "c3": card.StateOpen}, states)
}

func TestOpen_MovesWhatThereWasIntoEachBotsFirstChat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("../../store/migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("..", "..", "store", "migrations", "0128_chats.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES ('owner', 'person', 'Ada', ''), ('mira', 'bot', 'mira', 'x');
		INSERT INTO messages (id, sender, recipient, body, sent_at) VALUES ('m1', 'owner', 'mira', 'a', 1), ('work', 'mira', 'mira', 'b', 2);
		INSERT INTO tasks (message, bot, state) VALUES ('m1', 'mira', 'given'), ('work', 'mira', 'pending');
		INSERT INTO chat_settings (participant, name) VALUES ('mira', 'Sums');
		INSERT INTO chat_conversations (bot, name) VALUES ('mira', 'kept')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	repo := messagesqlite.New(db)

	chat, err := repo.Chat(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, message.Chat{
		ID: "mira", Bot: "mira", First: true, Name: "Sums", NamedBy: message.NamedByOwner,
		CreatedAt: time.UnixMilli(1).UTC(),
	}, chat)
	name, err := repo.ChatConversation(t.Context(), "mira", "fresh")
	require.NoError(t, err)
	assert.Equal(t, "fresh", name, "no message was given under the one kept")
	var of, lane sql.NullString
	require.NoError(t, db.QueryRow("SELECT m.chat, t.lane FROM messages m JOIN tasks t ON t.message = m.id WHERE m.id = 'm1'").Scan(&of, &lane))
	assert.Equal(t, [2]string{"mira", "mira"}, [2]string{of.String, lane.String})
	require.NoError(t, db.QueryRow("SELECT chat FROM messages WHERE id = 'work'").Scan(&of))
	assert.False(t, of.Valid, "the line of given work is in no chat")
}

// The other devices are told a name by when it was given, so each way of
// naming a chat says when.
func TestRepository_SaysWhenAChatWasNamed(t *testing.T) {
	c := newChats(t)
	named := func(chat string) time.Time {
		t.Helper()
		all, err := c.repo.Chats(t.Context(), "mira")
		require.NoError(t, err)
		at := slices.IndexFunc(all, func(one message.Chat) bool { return one.ID == chat })
		require.NotEqual(t, -1, at, chat)
		return all[at].NamedAt
	}
	since := time.Now().Add(-time.Second)
	past := func() {
		t.Helper()
		_, err := c.db.Exec("UPDATE chats SET named_at = 1")
		require.NoError(t, err)
	}
	assert.Zero(t, named("second"), "one that nothing named")

	require.NoError(t, c.repo.AddToNewChat(t.Context(), "from its first words", "side", message.Message{
		ID: "n1", Kind: message.KindChat, Sender: "owner", Recipient: "mira", Chat: "third", Body: "hi",
		SentAt: time.Now(), State: message.StateSent, Own: true, Chain: "n1",
	}, "mira"))
	assert.True(t, named("third").After(since), "named as it was made")

	past()
	require.NoError(t, c.repo.NameWork(t.Context(), "n1", "by its bot", nil, nil))
	assert.True(t, named("third").After(since), "named by its work")

	past()
	name := "by its owner"
	require.NoError(t, c.repo.SetChat(t.Context(), "third", message.ChatChange{Name: &name}))
	assert.True(t, named("third").After(since), "named by its owner")
	past()
	require.NoError(t, c.repo.SetChat(t.Context(), "third", message.ChatChange{Name: &name}))
	assert.EqualValues(t, 1, named("third").UnixMilli(), "the same name is not given anew")
}

// A work carries what a screen of this PC calls it by where its bot did
// not name it (ADR-0513).
func TestRepository_TellsWhatEachWorkWasAskedBy(t *testing.T) {
	long := strings.Repeat("가", 600)
	workers := &message.WokeWorkers{From: "t1", Ended: []message.WokeWorker{{ID: "w1", Name: "intro"}}}
	for _, one := range []struct {
		name, sender, body string
		woke               *message.Woke
		asked              string
		told               bool
	}{
		{name: "the owner's message", sender: "owner", body: "\n\t run the tests\nthen say", asked: "run the tests\nthen say"},
		{name: "a long one", sender: "owner", body: long, asked: strings.Repeat("가", 500)},
		{name: "another bot's letter", sender: "juno", body: "run the tests"},
		{name: "a worker's news", sender: "owner", body: "news", woke: &message.Woke{Workers: workers}, asked: "news", told: true},
		{name: "a given work's line", sender: "owner", body: "given", woke: &message.Woke{Given: &message.GivenWork{}}},
	} {
		t.Run(one.name, func(t *testing.T) {
			c := newChats(t)
			require.NoError(t, c.repo.Add(t.Context(), message.Message{
				ID: "a1", Kind: message.KindChat, Sender: one.sender, Recipient: "mira", Body: one.body,
				Woke: one.woke, SentAt: time.Now(), State: message.StateSent, Chain: "a1",
			}, "mira"))

			works, err := c.repo.WorksOf(t.Context(), []string{"a1"})

			require.NoError(t, err)
			require.Len(t, works, 1)
			assert.Equal(t, one.asked, works[0].Asked)
			if one.told {
				require.NotNil(t, works[0].Woke)
				assert.Equal(t, workers, works[0].Woke.Workers)
			} else {
				assert.Nil(t, works[0].Woke)
			}
		})
	}
}
