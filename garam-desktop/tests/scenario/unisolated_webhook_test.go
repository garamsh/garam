package scenario_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// TestUnisolated_TheAppsHubMakesNoWebhook holds ADR-0451 decision 11 in
// the hub as the app wires it, for a bot the daemon names and for every
// bot of a PC in developer mode.
func TestUnisolated_TheAppsHubMakesNoWebhook(t *testing.T) {
	on, seats := false, &developing{}
	s := beginWith(t, func(p *app.HubParts) {
		p.Errands = noErrands{}
		seats.SeatPlace, seats.on = p.Daemon, &on
		p.Seats = seats
	})
	ctx := t.Context()
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "mira", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	_, err = s.hub.Participants.SetEngine(ctx, "mira", "codex")
	require.NoError(t, err)
	app.ConnectRequests(s.hub, "pc-1", &oneRequest{}, recorded{})
	made, err := s.hub.Automations.Create(ctx, automation.Draft{
		Spec:        automation.Spec{Bot: "mira", Webhook: true, On: true},
		Instruction: "Say what was pushed.",
	})
	require.NoError(t, err)

	on = true
	_, err = s.hub.Automations.Hook(ctx, made.ID)
	assert.ErrorIs(t, err, automation.ErrWebhookDeveloperMode)

	seats.named = []string{"mira"}
	_, err = s.hub.Automations.Hook(ctx, made.ID)
	assert.ErrorIs(t, err, automation.ErrWebhookUnisolated)

	on, seats.named = false, nil
	_, err = s.hub.Automations.Hook(ctx, made.ID)
	assert.NoError(t, err)
}
