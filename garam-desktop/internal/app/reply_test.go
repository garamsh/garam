package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// replied holds one reply nobody was told of.
type replied struct{ message.Service }

func (replied) Notify(_ context.Context, tell func(message.Message) error) error {
	return tell(message.Message{ID: "m1", Sender: "mira", Body: "done"})
}

func TestReplyNotifierRun_NamesTheBotThatReplied(t *testing.T) {
	var sent []app.Notification
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error { return context.Canceled }

	app.NewReplyNotifier(replied{}, send, sleep).Run(t.Context(), func(err error) { t.Error(err) })

	assert.Equal(t, []app.Notification{
		{ID: "m1", Bot: "mira", Title: "mira replied", Body: "Open garam to read it."},
	}, sent)
}
