package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

type limitedMira struct{}

func (limitedMira) TellLimited(_ context.Context, tell func(string) error) error { return tell("mira") }

func TestWakeNotifierRun_SaysWhichBotALimitHolds(t *testing.T) {
	var sent []app.Notification
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error { return context.Canceled }

	app.NewWakeNotifier(limitedMira{}, send, sleep, nil).Run(t.Context(), func(err error) { t.Error(err) })

	assert.Equal(t, []app.Notification{{
		Bot: "mira", Title: "Messages are waiting for mira",
		Body: "A limit was reached, so it is not woken now. What piled up is kept.",
	}}, sent)
}
