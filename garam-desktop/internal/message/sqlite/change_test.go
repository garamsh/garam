package sqlite_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	asksqlite "github.com/garamsh/garam/garam-desktop/internal/ask/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/card"
)

func openHub(t *testing.T) (*sql.DB, *messagesqlite.Repository) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, id := range []string{"owner", "mira"} {
		_, err = db.Exec(`INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'x')`, id, id)
		require.NoError(t, err)
	}
	return db, messagesqlite.New(db)
}

func chat(id, sender, recipient string) message.Message {
	return message.Message{
		ID: id, Kind: message.KindChat, Sender: sender, Recipient: recipient, Body: id,
		SentAt: time.UnixMilli(1), State: message.StateSent,
	}
}

// after reads every change after number, and the number of the last.
func after(t *testing.T, r *messagesqlite.Repository, number int64) (all []message.Change, last int64) {
	t.Helper()
	page, err := r.Changes(t.Context(), number, 1000)
	require.NoError(t, err)
	require.False(t, page.More)
	last = number
	if len(page.Changes) > 0 {
		last = page.Changes[len(page.Changes)-1].Number
	}
	return page.Changes, last
}

// named writes each change as its kind and ID, and "gone" where it is.
func named(changes []message.Change) []string {
	names := []string{}
	for _, c := range changes {
		name := string(c.Kind) + " " + c.ID
		if c.Gone {
			name += " gone"
		}
		names = append(names, name)
	}
	return names
}

func TestRepositoryChanges_NumbersEveryChangeOfAChat(t *testing.T) {
	db, r := openHub(t)
	cards := asksqlite.New(db)
	ctx := t.Context()
	at := time.UnixMilli(5)
	exec := func(query string) error {
		_, err := db.ExecContext(ctx, query)
		return err
	}
	total := 3
	name, archived := "Mira's", true
	held := chat("h1", "mira", "owner")
	held.State = message.StateHeld
	reply := chat("r1", "mira", "owner")
	reply.Result, reply.RepliedTo = true, "m1"
	row := ask.Row{Card: ask.Card{ID: "c1", Bot: "mira", Task: "m1", Kind: card.KindSend, State: card.StateOpen, AskedAt: at}, Effect: []byte("{}")}
	changedRow := row
	changedRow.Revision = "2"

	// Each step names what it alone changes.
	steps := []struct {
		name string
		do   func() error
		want []string
	}{
		{"a message with a task", func() error { return r.Add(ctx, chat("m1", "owner", "mira"), "mira") },
			[]string{"message m1", "work m1"}},
		{"the task given", func() error { return r.Given(ctx, "m1") }, []string{"work m1", "message m1"}},
		{"the task started", func() error { return r.Started(ctx, "m1", at) }, []string{"work m1"}},
		{"why it waits", func() error { return r.Reason(ctx, "m1", "usage") }, []string{"message m1"}},
		{"the account moved", func() error { return r.Moved(ctx, "m1", "second") }, []string{"message m1"}},
		{"the task run again", func() error { return r.Restarted(ctx, "m1") }, []string{"message m1"}},
		{"a command stopped for memory", func() error { return r.StoppedForMemory(ctx, "m1") }, []string{"message m1"}},
		{"the conversation forgetting", func() error {
			return errorsOf(r.TurnOf(ctx, "m1", "conversation", true), r.Began(ctx, "m1"))
		}, []string{"message m1"}},
		{"the work named", func() error { return r.NameWork(ctx, "m1", "sums", nil, &total) }, []string{"work m1"}},
		{"news of the work", func() error { return r.News(ctx, "m1", at) }, []string{"work m1"}},
		{"a stop asked", func() error { return r.AskStop(ctx, "m1", true) }, []string{"work m1"}},
		{"a step kept", func() error {
			return r.KeepSteps(ctx, "m1", message.StepChanges{Revision: 1, Total: 1})
		}, []string{"work m1"}},
		{"the work's end", func() error { return r.Ended(ctx, "m1", at) }, []string{"work m1"}},
		{"the task ended with a reply", func() error {
			_, err := r.Finish(ctx, "m1", message.TaskDone, "", &reply)
			return err
		}, []string{"work m1", "message m1", "message r1"}},
		{"the chat read", func() error { return r.ReadChat(ctx, "owner", "mira") }, []string{"message r1"}},
		{"the chat read again", func() error { return r.ReadChat(ctx, "owner", "mira") }, []string{}},
		{"a held message", func() error { return r.Add(ctx, held, "") }, []string{}},
		{"the held message sent", func() error {
			_, err := r.Release(ctx, "h1")
			return err
		}, []string{"message h1"}},
		{"the chat named", func() error { return r.SetChat(ctx, "mira", message.ChatChange{Name: &name}) },
			[]string{"chat mira"}},
		{"the chat archived", func() error { return r.SetChat(ctx, "mira", message.ChatChange{Archived: &archived}) },
			[]string{"chat mira"}},
		{"a message taking it out of the archive", func() error { return r.Add(ctx, chat("m2", "mira", "owner"), "") },
			[]string{"chat mira", "message m2"}},
		{"the settings dropped", func() error { return exec("UPDATE chats SET name = '', named_by = '', archived = 0") }, []string{"chat mira"}},
		{"a card", func() error { return cards.Add(ctx, row, false) }, []string{"card c1"}},
		{"the card's facts", func() error { return cards.Change(ctx, changedRow) }, []string{"card c1"}},
		{"the card withdrawn", func() error { return cards.Withdraw(ctx, "c1", time.Now()) }, []string{"card c1"}},
		{"the card put off", func() error { return cards.Defer(ctx, "c1") }, []string{"card c1 gone"}},
		{"the card dropped", func() error { return cards.Drop(ctx, "c1") }, []string{"card c1 gone"}},
		{"a task deleted by itself", func() error { return exec("DELETE FROM tasks") }, []string{"work m1 gone"}},
		{"messages deleted", func() error { return r.DeleteMessages(ctx, []string{"m1", "m2"}, "") },
			[]string{"message m1 gone", "message m2 gone", "message r1"}},
	}
	var last int64
	for _, step := range steps {
		require.NoError(t, step.do(), step.name)
		var changes []message.Change
		changes, last = after(t, r, last)
		assert.ElementsMatch(t, step.want, named(changes), step.name)
		for _, c := range changes {
			assert.Equal(t, [2]string{"mira", "owner"}, c.Sides, step.name)
		}
	}
}

func errorsOf(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func TestRepositoryChanges_AnswersEachThingAsItStandsAPageAtATime(t *testing.T) {
	_, r := openHub(t)
	ctx := t.Context()
	withFile := chat("m1", "owner", "mira")
	withFile.Uploads = []message.Upload{{Name: "a.txt", Type: "text/plain", Data: []byte("a")}}
	require.NoError(t, r.Add(ctx, withFile, "mira"))
	require.NoError(t, r.Add(ctx, chat("m2", "mira", "owner"), ""))
	name := "Sums"
	require.NoError(t, r.SetChat(ctx, "mira", message.ChatChange{Name: &name}))
	require.NoError(t, r.ReadChat(ctx, "mira", "owner"))

	first, err := r.Changes(ctx, 0, 2)
	require.NoError(t, err)
	rest, err := r.Changes(ctx, first.Changes[len(first.Changes)-1].Number, 2)
	require.NoError(t, err)

	assert.True(t, first.More)
	assert.False(t, rest.More)
	all := append(first.Changes, rest.Changes...)
	require.Equal(t, []string{"work m1", "message m2", "chat mira", "message m1"}, named(all))
	assert.IsIncreasing(t, []int64{all[0].Number, all[1].Number, all[2].Number, all[3].Number})
	require.NotNil(t, all[0].Work)
	assert.Equal(t, message.WorkWaiting, all[0].Work.State)
	require.NotNil(t, all[2].Chat)
	assert.Equal(t, "Sums", all[2].Chat.Name)
	require.NotNil(t, all[3].Message)
	assert.True(t, all[3].Message.Read)
	assert.Equal(t, message.TaskPending, all[3].Message.Task)
	require.Len(t, all[3].Message.Files, 1)
	assert.Equal(t, "a.txt", all[3].Message.Files[0].Name)
	assert.Less(t, all[3].Message.Place, all[1].Message.Place)
}

func TestRepositoryHistory_ReadsAChatBackFiftyAtATime(t *testing.T) {
	_, r := openHub(t)
	ctx := t.Context()
	for i := range 120 {
		require.NoError(t, r.Add(ctx, chat(fmt.Sprintf("m%03d", i), "owner", "mira"), ""))
	}
	held := chat("held", "mira", "owner")
	held.State = message.StateHeld
	require.NoError(t, r.Add(ctx, held, ""))
	_, latest := after(t, r, 0)

	var ids [][]string
	var before int64
	for {
		page, err := r.History(ctx, "owner", "mira", before)
		require.NoError(t, err)
		assert.Equal(t, latest, page.Number)
		of := []string{}
		for _, e := range page.Entries {
			of = append(of, e.ID)
		}
		ids = append(ids, of)
		if before = page.Older; before == 0 {
			break
		}
	}

	require.Len(t, ids, 3)
	assert.Len(t, ids[0], message.HistoryPageSize)
	assert.Equal(t, []string{"m070", "m119"}, []string{ids[0][0], ids[0][49]})
	assert.Equal(t, []string{"m020", "m069"}, []string{ids[1][0], ids[1][49]})
	require.Len(t, ids[2], 20)
	assert.Equal(t, []string{"m000", "m019"}, []string{ids[2][0], ids[2][19]})
}

func TestRepositoryChanges_HoldsWhatIsDeletedBetweenTwoPages(t *testing.T) {
	_, r := openHub(t)
	ctx := t.Context()
	require.NoError(t, r.Add(ctx, chat("m1", "owner", "mira"), ""))
	require.NoError(t, r.Add(ctx, chat("m2", "mira", "owner"), ""))
	first, err := r.Changes(ctx, 0, 1)
	require.NoError(t, err)

	require.NoError(t, r.DeleteMessages(ctx, []string{"m1", "m2"}, ""))
	rest, last := after(t, r, first.Changes[0].Number)

	assert.Equal(t, []string{"message m1"}, named(first.Changes))
	assert.ElementsMatch(t, []string{"message m1 gone", "message m2 gone"}, named(rest))
	assert.Greater(t, last, first.Changes[0].Number)
}

func TestRepositoryChanges_NeverGivesANumberAgain(t *testing.T) {
	db, r := openHub(t)
	ctx := t.Context()
	require.NoError(t, r.Add(ctx, chat("m1", "owner", "mira"), ""))
	_, last := after(t, r, 0)
	_, err := db.ExecContext(ctx, "DELETE FROM changes WHERE number = ?", last)
	require.NoError(t, err)

	require.NoError(t, r.Add(ctx, chat("m2", "owner", "mira"), ""))
	changes, _ := after(t, r, 0)

	require.Equal(t, []string{"message m2"}, named(changes))
	assert.Greater(t, changes[0].Number, last)
}

func TestRepositoryChatChanges_ReadsOneChatAlone(t *testing.T) {
	db, r := openHub(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `INSERT INTO participants (id, kind, name, role) VALUES ('noa', 'bot', 'noa', 'x')`)
	require.NoError(t, err)
	require.NoError(t, r.Add(ctx, chat("m1", "owner", "mira"), "mira"))
	require.NoError(t, r.Add(ctx, chat("n1", "owner", "noa"), "noa"))
	name := "Sums"
	require.NoError(t, r.SetChat(ctx, "noa", message.ChatChange{Name: &name}))
	require.NoError(t, r.DeleteMessages(ctx, []string{"m1"}, ""))

	first, err := r.ChatChanges(ctx, "owner", "mira", 0, 1)
	require.NoError(t, err)
	rest, err := r.ChatChanges(ctx, "mira", "owner", first.Changes[0].Number, 10)
	require.NoError(t, err)

	assert.True(t, first.More)
	assert.False(t, rest.More)
	assert.ElementsMatch(t, []string{"work m1 gone", "message m1 gone"}, named(append(first.Changes, rest.Changes...)))
	other, err := r.ChatChanges(ctx, "noa", "owner", 0, 10)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"work n1", "message n1", "chat noa"}, named(other.Changes))
}
