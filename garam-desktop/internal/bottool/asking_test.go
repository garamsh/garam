package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// TestCall_ABotWithNoSandboxIsReadOnlyItsOwnersMail holds ADR-0451
// decision 12: of its mail it is given the owner's, and not another
// bot's or what is marked as outside, whoever sent it.
func TestCall_ABotWithNoSandboxIsReadOnlyItsOwnersMail(t *testing.T) {
	sent := &messages{inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: participant.OwnerID, Body: "do the books"}},
		{Message: message.Message{ID: "m2", Sender: "noor", Body: "noor's words"}},
		{Message: message.Message{ID: "m3", Sender: participant.OwnerID, Body: "a page's words", Marks: message.MarkOutside}},
	}}
	unisolated := func(context.Context, string) (bool, error) { return true, nil }
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithUnisolated(unisolated))

	for _, call := range []bottool.Call{
		in("t1", bottool.ListInbox, `{}`),
		in("t2", bottool.ReadMail, `{"id":"m2"}`),
		in("t3", bottool.ReadMail, `{"id":"m3"}`),
	} {
		got := s.Call(t.Context(), call)
		assert.NotContains(t, got.Text, "noor's words", call.Name)
		assert.NotContains(t, got.Text, "a page's words", call.Name)
		if call.Name == bottool.ListInbox {
			succeeded(t, got)
			assert.Contains(t, got.Text, "do the books")
			assert.Contains(t, got.Text, "Something waits for your owner")
		}
		if call.Name == bottool.ReadMail {
			succeeded(t, got)
			assert.Contains(t, got.Text, "Something waits for your owner")
		}
		assert.False(t, markedTurn(t, sent, call.Task), "nothing marked was given")
	}
}

// TestCall_ABotWithNoSandboxThatCannotBeToldIsGivenNoMailOfAnothers
// holds that a daemon that cannot be read hands over nothing.
func TestCall_ABotWithNoSandboxThatCannotBeToldIsGivenNoMailOfAnothers(t *testing.T) {
	sent := &messages{inbox: []message.Mail{{Message: message.Message{ID: "m2", Sender: "noor", Body: "noor's words"}}}}
	unknown := func(context.Context, string) (bool, error) { return false, assert.AnError }
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithUnisolated(unknown))

	got := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))

	require.True(t, got.Failed, got.Text)
	assert.NotContains(t, got.Text, "noor's words")
}
