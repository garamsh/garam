package bottool_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// inRun are messages that note the run each read of an inbox is under.
type inRun struct {
	*messages
	runs []string
}

func (r *inRun) Inbox(ctx context.Context, bot string) ([]message.Mail, error) {
	r.runs = append(r.runs, botrun.Of(ctx))
	return r.messages.Inbox(ctx, bot)
}

func TestCall_IsUnderTheRunOfTheTaskItComesFrom(t *testing.T) {
	sent := &inRun{messages: &messages{}}
	var unread error
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithRuns(func(ctx context.Context, bot, task string) (context.Context, error) {
			return botrun.WithID(ctx, bot+"'s "+task), unread
		}))

	first := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))
	second := s.Call(t.Context(), in("t2", bottool.ListInbox, `{}`))
	unread = errors.New("the disk is full")
	third := s.Call(t.Context(), in("t3", bottool.ListInbox, `{}`))

	succeeded(t, first)
	succeeded(t, second)
	assert.Equal(t, []string{"mira's t1", "mira's t2"}, sent.runs)
	assert.True(t, third.Failed, "a call whose run cannot be read is not made")
}

// A garam that cannot be told of outside words keeps them from the bot.
func TestCall_GivesNoOutsideWordsWhereTheTurnCannotBeMarked(t *testing.T) {
	sent := &messages{inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "a page's words", Marks: message.MarkOutside}},
	}, pressed: map[string]bool{"m1": true}}
	s := bottool.NewService(unmarked{sent}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	got := s.Call(t.Context(), in("t1", bottool.ReadMail, `{"id":"m1"}`))

	assert.True(t, got.Failed)
	assert.NotContains(t, got.Text, "a page's words")
}

// unmarked are messages whose turns cannot be marked.
type unmarked struct{ *messages }

func (unmarked) MarkTurn(context.Context, string, string, message.Marks) error {
	return message.ErrRunWaits
}
