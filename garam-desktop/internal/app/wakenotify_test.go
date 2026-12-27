package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

type limitedMira struct{ kind message.LimitKind }

func (l limitedMira) TellLimited(_ context.Context, tell func(message.Limited) error) error {
	return tell(message.Limited{Bot: "mira", Kind: l.kind})
}

type named struct{}

func (named) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, Name: "Mira Kim"}, nil
}

func TestWakeNotifierRun_SaysWhichBotIsHeldBackAndByWhat(t *testing.T) {
	for kind, want := range map[message.LimitKind]app.Notification{
		message.LimitHour: {
			Bot: "mira", Title: "Messages are waiting for Mira Kim",
			Body: "A limit was reached, so it is not woken now. What piled up is kept.",
		},
		message.LimitFailing: {
			Bot: "mira", Title: "Waking Mira Kim keeps failing",
			Body: "It is woken again, less and less often. The messages are kept.",
		},
	} {
		var sent []app.Notification
		send := func(n app.Notification) error { sent = append(sent, n); return nil }
		sleep := func(context.Context, time.Duration) error { return context.Canceled }

		app.NewWakeNotifier(limitedMira{kind}, named{}, send, sleep, nil).
			Run(t.Context(), func(err error) { t.Error(err) })

		assert.Equal(t, []app.Notification{want}, sent)
	}
}
