package bottool_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

const askInChat = "ask you about it in your chat"

// TestCall_GivenWorkIsNotGivenMailFromOutside holds ADR-0481 decision 9
// for the mail this PC keeps: a list hides the words, a read fails, and
// neither marks the turn.
func TestCall_GivenWorkIsNotGivenMailFromOutside(t *testing.T) {
	sent := &messages{work: true, inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "hi", Marks: message.MarkOutside}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, always)

	listed := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))
	read := s.Call(t.Context(), in("t1", bottool.ReadMail, `{"id":"m1"}`))

	succeeded(t, listed)
	assert.Contains(t, listed.Text, askInChat)
	require.True(t, read.Failed, read.Text)
	assert.Contains(t, read.Text, askInChat)
	assert.NotContains(t, read.Text, `"hi"`)
	assert.False(t, markedTurn(t, sent, "t1"))

	sent.work = false
	read = s.Call(t.Context(), in("t2", bottool.ReadMail, `{"id":"m1"}`))
	succeeded(t, read)
	assert.Contains(t, read.Text, "hi", "the owner's turn reads it")
}

// TestCall_AWorkersWakeInGivenWorkIsNotGivenMailFromOutside holds that a
// wake by a worker of given work, which is both, is as closed as the work.
func TestCall_AWorkersWakeInGivenWorkIsNotGivenMailFromOutside(t *testing.T) {
	sent := &messages{work: true, woken: true, inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "hi", Marks: message.MarkOutside}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, always,
		bottool.WithContacts(teams{}))

	listed := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))
	read := s.Call(t.Context(), in("t1", bottool.ReadMail, `{"id":"m1"}`))

	succeeded(t, listed)
	assert.NotContains(t, listed.Text, `"hi"`)
	assert.NotContains(t, listed.Text, `"help"`)
	require.True(t, read.Failed, read.Text)
	assert.NotContains(t, read.Text, `"hi"`)
	assert.False(t, markedTurn(t, sent, "t1"))
}

// TestCall_GivenWorkIsNotGivenATeamsMail holds the same of the mail of a
// team, which garam keeps and gives no mark.
func TestCall_GivenWorkIsNotGivenATeamsMail(t *testing.T) {
	sent := &messages{work: true}
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, always,
		bottool.WithContacts(teams{}))

	listed := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))

	succeeded(t, listed)
	assert.NotContains(t, listed.Text, `"help"`)
	assert.Contains(t, listed.Text, askInChat)
	assert.False(t, markedTurn(t, sent, "t1"))
}

// TestCall_GivenWorkReadsWhatGaramJudges holds that what garam keeps is
// given as garam answers it, and marks the turn.
func TestCall_GivenWorkReadsWhatGaramJudges(t *testing.T) {
	sent := &messages{work: true}
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(),
		bottool.Coworks{Organization: &orgCowork{}}, &servers{}, nil, always)

	succeeded(t, s.Call(t.Context(), in("t1", bottool.FindInCowork, `{"query":"road"}`)))

	assert.True(t, markedTurn(t, sent, "t1"))
}
