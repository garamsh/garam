package bottool_test

import (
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
	sent := &messages{askers: []string{"noor"}, inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "noor's words"}},
		{Message: message.Message{ID: "m2", Sender: "noor", Body: "a page's words", Marks: message.MarkOutside}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithUnisolated(d.of))

	got := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))

	succeeded(t, got)
	assert.Contains(t, got.Text, "noor's words")
	assert.NotContains(t, got.Text, "a page's words")
}
