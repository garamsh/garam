package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/hostedbot"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// noRegistrations is a PC with no registered bot.
type noRegistrations struct{ registeredbot.Service }

func (noRegistrations) Standing(context.Context, string) (string, registeredbot.State, bool, error) {
	return "", "", false, nil
}

// hostings answers the standing of the hosted bots it holds.
type hostings struct {
	hostedbot.Service
	states map[string]hostedbot.State
}

func (h hostings) Standing(_ context.Context, bot string) (string, hostedbot.State, bool, error) {
	state, ok := h.states[bot]
	if !ok {
		return "", "", false, nil
	}
	return "acme", state, true, nil
}

func TestOrgBots_AHostedBotStandsAsARegisteredOne(t *testing.T) {
	bots := orgBots{registered: noRegistrations{}, hosted: hostings{states: map[string]hostedbot.State{
		"ada": hostedbot.StateHosting, "bea": hostedbot.StateStopped, "cy": hostedbot.StateReturned,
	}}}
	late := &lateRegistrations{registered: noRegistrations{}, standing: bots}

	for bot, want := range map[string]permission.Standing{
		"ada": permission.StandingActive, "bea": permission.StandingActive, "cy": permission.StandingEnded,
		"mine": permission.StandingNone,
	} {
		standing, channel, err := late.Standing(t.Context(), bot)
		require.NoError(t, err)
		assert.Equal(t, want, standing, bot)
		if want == permission.StandingActive {
			// Bound to its organization's channel, the rule that refuses a
			// personal bot's chat with an organization's bot holds for it.
			assert.Equal(t, correspondentID("acme"), channel, bot)
		}
	}
	registered, err := registeredBots{bots}.Registered(t.Context(), "ada")
	require.NoError(t, err)
	assert.True(t, registered, "the owner's tools are not served a hosted bot")
}
