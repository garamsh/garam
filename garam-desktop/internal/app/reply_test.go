package app_test

import (
	"context"
	"errors"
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

// handed holds one hand-off nobody was told of.
type handed struct{ message.Service }

func (handed) Notify(_ context.Context, tell func(message.Message) error) error {
	return tell(message.Message{ID: "w1", Sender: "mira", Body: "yours now", Item: "draft"})
}

// told runs a ReplyNotifier over messages once, naming items by titles,
// and answers what it sent and the failures it reported.
func told(t *testing.T, messages message.Service, titles app.Titles) ([]app.Notification, []error) {
	t.Helper()
	var sent []app.Notification
	var failed []error
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error { return context.Canceled }

	app.NewReplyNotifier(messages, titles, send, sleep, nil).Run(t.Context(), func(err error) {
		failed = append(failed, err)
	})
	return sent, failed
}

func TestReplyNotifierRun_NamesTheBotThatReplied(t *testing.T) {
	titles := func(context.Context, string) (string, error) {
		t.Error("a reply names no item")
		return "", nil
	}

	sent, failed := told(t, replied{}, titles)

	assert.Empty(t, failed)
	assert.Equal(t, []app.Notification{
		{ID: "m1", Chat: "mira", Title: "mira replied", Body: "Open garam to read it."},
	}, sent)
}

func TestReplyNotifierRun_NamesTheBotThatWroteAChatAnsweringNothing(t *testing.T) {
	titles := func(context.Context, string) (string, error) {
		t.Error("a chat names no item")
		return "", nil
	}

	sent, failed := told(t, wrote{}, titles)

	assert.Empty(t, failed)
	assert.Equal(t, []app.Notification{
		{ID: "c1", Chat: "mira", Title: "mira wrote to you", Body: "Open garam to read it."},
	}, sent)
}

func TestReplyNotifierRun_NamesTheItemHandedOn(t *testing.T) {
	titles := func(_ context.Context, id string) (string, error) {
		assert.Equal(t, "draft", id)
		return "Launch post", nil
	}

	sent, failed := told(t, handed{}, titles)

	assert.Empty(t, failed)
	assert.Equal(t, []app.Notification{
		{ID: "w1", Item: "draft", Title: "mira handed you Launch post", Body: "Open garam to see it."},
	}, sent)
}

func TestReplyNotifierRun_TellsOfAnItemWhoseTitleIsUnreadable(t *testing.T) {
	gone := errors.New("no such item")
	titles := func(context.Context, string) (string, error) { return "", gone }

	sent, failed := told(t, handed{}, titles)

	require.Len(t, failed, 1)
	assert.ErrorIs(t, failed[0], gone)
	assert.Equal(t, []app.Notification{
		{ID: "w1", Item: "draft", Title: "mira handed you an item", Body: "Open garam to see it."},
	}, sent)
}
