package outside_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
)

// unread is the messages where none can be read.
type unread struct{ outside.Messages }

func (unread) Message(context.Context, string) (message.Message, error) {
	return message.Message{}, errors.New("the database is busy")
}

// A message not known to be the owner's own is not given to their bot.
func TestCalls_AreUnreachableWhereTheMessageCannotBeRead(t *testing.T) {
	daemon := newBots()
	s := outside.New(daemon, unread{}, nil, time.Now)

	calls := map[string]error{
		"give": s.Give(t.Context(), "mira", "M", message.Given{Content: "content"}),
		"take": s.Take(t.Context(), "mira", "M"),
		"stop": s.Stop(t.Context(), "mira", "M"),
	}
	_, calls["read"] = s.Read(t.Context(), "mira", "M")

	for name, err := range calls {
		assert.ErrorIs(t, err, message.ErrUnreachable, name)
	}
	assert.Empty(t, daemon.gives)
	assert.Empty(t, daemon.stopped)
}

// What a PC that was off could not do is given the time to be done.
func TestGive_EndsNothingAsTooLongSoonAfterTheAppStarts(t *testing.T) {
	r := newRig(t)
	r.world.reason = "paused"
	m := r.fire("body")
	r.now = m.SentAt.Add(48 * time.Hour)
	r.open()

	r.deliver()
	r.now = r.now.Add(4 * time.Minute)
	r.deliver()
	assert.Equal(t, message.TaskPending, r.entry(m.ID).Task)

	r.now = r.now.Add(2 * time.Minute)
	r.deliver()
	assert.Equal(t, message.ReasonWaitedTooLong, r.entry(m.ID).Reason)
}
