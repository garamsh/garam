package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/material"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

type noted struct {
	material.Service
	messages  []string
	documents []string
	fails     error
}

func (n *noted) Message(_ context.Context, kind material.Kind, id, sender, recipient string) error {
	if n.fails != nil {
		return n.fails
	}
	n.messages = append(n.messages, string(kind)+":"+id+":"+sender+">"+recipient)
	return nil
}

func (n *noted) Document(_ context.Context, bot, id string) error {
	if n.fails != nil {
		return n.fails
	}
	n.documents = append(n.documents, bot+":"+id)
	return nil
}

func keptMessages(t *testing.T, n *noted) recordedMessages {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for _, id := range []string{"owner", "ada", "reg"} {
		_, err := db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, '')", id, id)
		require.NoError(t, err)
	}
	return recordedMessages{Repository: messagesqlite.New(db), material: &lateMaterial{material: n}}
}

func draft(id string, kind message.Kind, state message.State) message.Message {
	return message.Message{ID: id, Kind: kind, Sender: "reg", Recipient: "ada", Body: "b", SentAt: time.Unix(1, 0), State: state}
}

func TestRecordedMessages_RecordsASentMailAndChatAndNotAHeldOneUntilItIsReleased(t *testing.T) {
	n := &noted{}
	r := keptMessages(t, n)
	require.NoError(t, r.Add(t.Context(), draft("m1", message.KindMail, message.StateSent), ""))
	require.NoError(t, r.Add(t.Context(), draft("m2", message.KindChat, message.StateSent), ""))
	require.NoError(t, r.Add(t.Context(), draft("m3", message.KindMail, message.StateHeld), ""))
	assert.Equal(t, []string{"mail:m1:reg>ada", "chat:m2:reg>ada"}, n.messages)

	released, err := r.Release(t.Context(), "m3", "")
	require.NoError(t, err)
	require.True(t, released)
	assert.Equal(t, []string{"mail:m1:reg>ada", "chat:m2:reg>ada", "mail:m3:reg>ada"}, n.messages)
}

func TestRecordedMessages_RecordsATasksResultWhereItIsKeptAsAReply(t *testing.T) {
	n := &noted{}
	r := keptMessages(t, n)
	task := draft("t1", message.KindChat, message.StateSent)
	task.Sender, task.Recipient = "ada", "reg"
	require.NoError(t, r.Add(t.Context(), task, "reg"))
	reply := message.Message{ID: "r1", Kind: message.KindChat, Sender: "reg", Recipient: "ada", Body: "done", State: message.StateSent, Result: true, RepliedTo: "t1"}
	finished, err := r.Finish(t.Context(), "t1", message.TaskDone, &reply)
	require.NoError(t, err)
	require.True(t, finished)
	assert.Equal(t, []string{"chat:t1:ada>reg", "chat:r1:reg>ada"}, n.messages)
}

type tools struct {
	bottool.Service
	answer bottool.Answer
}

func (t tools) Call(context.Context, bottool.Call) bottool.Answer { return t.answer }

func call(name string, args string) bottool.Call {
	return bottool.Call{Bot: "ada", Name: name, Arguments: json.RawMessage(args)}
}

func TestRecordedTools_RecordsTheDocumentABotReadsWritesOrCreatesAndNotAFailedCall(t *testing.T) {
	n := &noted{}
	l := &lateMaterial{material: n}
	ok := recordedTools{Service: tools{answer: bottool.Answer{Text: "{}"}}, material: l}
	ok.Call(t.Context(), call(bottool.ReadDocument, `{"id":"d1"}`))
	ok.Call(t.Context(), call(bottool.WriteDraft, `{"document":"d2"}`))
	ok.Call(t.Context(), call(bottool.ListDocuments, `{}`))
	recordedTools{Service: tools{answer: bottool.Answer{Text: "{}", Failed: true}}, material: l}.Call(t.Context(), call(bottool.ReadDocument, `{"id":"d3"}`))
	recordedTools{Service: tools{answer: bottool.Answer{Text: `{"id":"d4"}`}}, material: l}.Call(t.Context(), call(bottool.CreateDocument, `{"title":"t"}`))
	assert.Equal(t, []string{"ada:d1", "ada:d2", "ada:d4"}, n.documents)
}

func TestRecordedTools_RecordsTheDocumentOfADraftAndASuggestionFromTheAnswer(t *testing.T) {
	n := &noted{}
	l := &lateMaterial{material: n}
	for _, c := range []struct{ tool, answer string }{
		{bottool.ReadDraft, `{"id":"c1","document":"d5"}`},
		{bottool.DecideDraft, `{"id":"c1","document":"d6"}`},
		{bottool.DecideSuggestion, `{"id":"s1","document":"d7"}`},
	} {
		recordedTools{Service: tools{answer: bottool.Answer{Text: c.answer}}, material: l}.Call(t.Context(), call(c.tool, `{"id":"x"}`))
	}
	recordedTools{Service: tools{answer: bottool.Answer{Text: "{}"}}, material: l}.Call(t.Context(), call(bottool.ListSuggestions, `{"id":"d8"}`))
	assert.Equal(t, []string{"ada:d5", "ada:d6", "ada:d7", "ada:d8"}, n.documents)
}

func TestRecordedTools_LogsAnAnswerThatNamesNoDocumentAndRecordsNothing(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	n := &noted{}
	l := &lateMaterial{material: n}
	for _, text := range []string{"not json", `{"title":"t"}`} {
		a := recordedTools{Service: tools{answer: bottool.Answer{Text: text}}, material: l}.Call(t.Context(), call(bottool.CreateDocument, `{"title":"t"}`))
		assert.Equal(t, text, a.Text)
		assert.False(t, a.Failed)
	}
	assert.Empty(t, n.documents)
	assert.Equal(t, 2, bytes.Count(logged.Bytes(), []byte("level=ERROR")))
	assert.Contains(t, logged.String(), "create_document")
}

func TestRecording_AFailingRecorderRefusesNothing(t *testing.T) {
	n := &noted{fails: errors.New("disk full")}
	r := keptMessages(t, n)
	require.NoError(t, r.Add(t.Context(), draft("m1", message.KindMail, message.StateSent), ""))
	got, err := r.Message(t.Context(), "m1")
	require.NoError(t, err)
	assert.Equal(t, "m1", got.ID)

	a := recordedTools{Service: tools{answer: bottool.Answer{Text: "{}"}}, material: &lateMaterial{material: n}}.
		Call(t.Context(), call(bottool.ReadDocument, `{"id":"d1"}`))
	assert.False(t, a.Failed)
	assert.Equal(t, "{}", a.Text)
}
