package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// replied holds one reply nobody was told of.
type replied struct{ message.Service }

func (replied) Notify(_ context.Context, tell func(message.Message) error) error {
	return tell(message.Message{ID: "m1", Sender: "mira", Body: "done", RepliedTo: "m0"})
}

// wrote holds one chat nobody was told of, which answers nothing.
type wrote struct{ message.Service }

func (wrote) Notify(_ context.Context, tell func(message.Message) error) error {
	return tell(message.Message{ID: "c1", Sender: "mira", Body: "halfway there"})
}

// told runs a ReplyNotifier over messages once and answers what it sent
// and the failures it reported.
func told(t *testing.T, messages message.Service) ([]app.Notification, []error) {
	t.Helper()
	var sent []app.Notification
	var failed []error
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error { return context.Canceled }

	app.NewReplyNotifier(messages, send, sleep, nil).Run(t.Context(), func(err error) {
		failed = append(failed, err)
	})
	return sent, failed
}

func TestReplyNotifierRun_NamesTheBotThatReplied(t *testing.T) {
	sent, failed := told(t, replied{})

	assert.Empty(t, failed)
	assert.Equal(t, []app.Notification{
		{ID: "m1", Chat: "mira", Thread: "mira", Title: "mira replied", Body: "Open garam to read it."},
	}, sent)
}

func TestReplyNotifierRun_NamesTheBotThatWroteAChatAnsweringNothing(t *testing.T) {
	sent, failed := told(t, wrote{})

	assert.Empty(t, failed)
	assert.Equal(t, []app.Notification{
		{ID: "c1", Chat: "mira", Thread: "mira", Title: "mira wrote to you", Body: "Open garam to read it."},
	}, sent)
}

type repliedFurther struct{ message.Service }

func (repliedFurther) Notify(_ context.Context, tell func(message.Message) error) error {
	return tell(message.Message{ID: "m2", Sender: "mira", Chat: "mira~2", RepliedTo: "q"})
}

func TestReplyNotifierRun_NamesTheFurtherChatOfTheMessage(t *testing.T) {
	sent, failed := told(t, repliedFurther{})

	assert.Empty(t, failed)
	require.Len(t, sent, 1)
	assert.Equal(t, "mira~2", sent[0].Thread)
}
