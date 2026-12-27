package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// switched is the messages of one bot's switch.
type switched struct {
	message.Service
	on bool
}

func (s *switched) WakesFromBots(context.Context, string) (bool, error) { return s.on, nil }

func (s *switched) SetWakesFromBots(_ context.Context, _ string, on bool) error {
	s.on = on
	return nil
}

func TestWaking_ShowsTheSwitchOfABotThatCanBeWokenAlone(t *testing.T) {
	barrier := ""
	s := app.NewWakingService(&switched{on: true}, func(context.Context, string) (string, error) {
		return barrier, nil
	})

	require.NoError(t, s.SetWaking(t.Context(), "mira", false))
	got, err := s.Waking(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, app.BotWaking{}, got)

	require.NoError(t, s.SetWaking(t.Context(), "mira", true))
	barrier = app.WakeRegistered
	got, err = s.Waking(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, app.BotWaking{Barrier: app.WakeRegistered}, got)
}
