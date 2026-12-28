package bottool_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// TestCall_ABotWithNoSandboxIsReadTheRequestThatWasStarted holds ADR-0451
// decisions 12 and 13 together: what an asker's started request says is
// given, and what is marked as outside among it is not.
func TestCall_ABotWithNoSandboxIsReadTheRequestThatWasStarted(t *testing.T) {
	d := &noSandbox{on: true}
	sent := &messages{askers: map[string][]string{"m1": {"noor"}, "m2": {"noor"}}, inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "noor's words"}},
		{Message: message.Message{ID: "m2", Sender: "noor", Body: "a page's words", Marks: message.MarkOutside}},
		{Message: message.Message{ID: "m3", Sender: "noor", Body: "words noor did not start"}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithUnisolated(d.of))

	got := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))

	succeeded(t, got)
	assert.Contains(t, got.Text, "noor's words")
	assert.NotContains(t, got.Text, "a page's words")
	assert.NotContains(t, got.Text, "words noor did not start")
}

// An inbox read in part is not passed off as the whole of it.
func TestCall_AnInboxReadInPartFails(t *testing.T) {
	sent := &messages{inboxFails: errors.New("half read"), inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "noor's words"}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithUnisolated((&noSandbox{on: true}).of))

	assert.True(t, s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`)).Failed)
}

// The request a press started is read out and marked as read, and no
// other of its sender's (ADR-0451 decision 13).
func TestCall_ThePressedRequestIsReadAndTaken(t *testing.T) {
	sent := &messages{pressed: map[string]bool{"m1": true}, inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "the pressed words"}},
		{Message: message.Message{ID: "m2", Sender: "noor", Body: "other words"}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithUnisolated((&noSandbox{on: true}).of))

	got := s.Call(t.Context(), in("t1", bottool.ReadMail, `{"id":"m1"}`))
	succeeded(t, got)
	assert.Contains(t, got.Text, "the pressed words")
	s.Call(t.Context(), in("t1", bottool.ReadMail, `{"id":"m2"}`))

	assert.Equal(t, []string{"m1"}, sent.read)
}
