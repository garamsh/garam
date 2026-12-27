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

func (limitedMira) TellUnwoken(context.Context, func(message.Unwoken) error) error { return nil }

type written struct{}

func (written) TellLimited(context.Context, func(message.Limited) error) error { return nil }

func (written) TellUnwoken(_ context.Context, tell func(message.Unwoken) error) error {
	return tell(message.Unwoken{Bot: "mira", Sender: "acme"})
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

func TestWakeNotifierRun_SaysAnotherPersonWroteToABot(t *testing.T) {
	var sent []app.Notification
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error { return context.Canceled }

	app.NewWakeNotifier(written{}, named{}, send, sleep, nil).Run(t.Context(), func(err error) { t.Error(err) })

	assert.Equal(t, []app.Notification{{
		Bot: "mira", Title: "A message from Mira Kim for Mira Kim",
		Body: "Another person's message wakes no bot. It is kept in the Inbox.",
	}}, sent)
}
