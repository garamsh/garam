package scenario_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// TestAskers_AListedBotWakesOneWithoutIsolationWithNoAllow holds ADR-0451
// decision 13 in the hub as the app wires it.
func TestAskers_AListedBotWakesOneWithoutIsolationWithNoAllow(t *testing.T) {
	on, seats := false, &developing{}
	s := beginWith(t, func(p *app.HubParts) {
		seats.SeatPlace, seats.on = p.Daemon, &on
		p.Seats = seats
	})
	ctx := t.Context()
	for _, bot := range []string{"mira", "noor"} {
		_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: bot, SOUL: "You help."})
		require.NoError(t, err)
	}
	seats.named = []string{"noor"}
	require.NoError(t, s.hub.Messages.SetAsker(ctx, "noor", message.Asker{Bot: "mira", ByItself: true}))
	s.serve(t)
	s.chat(t, "mira", "write to noor")
	first := s.wake(t, "mira")

	require.False(t, s.call(t, "mira", bottool.SendMail, map[string]any{"to": "noor", "text": "the plan"}).IsError)

	waiting, err := s.hub.Messages.Held(ctx)
	require.NoError(t, err)
	assert.Empty(t, waiting)
	s.end(t, "mira", first.id, "sent")
	s.deliver(t)
	s.wake(t, "noor")
	assert.Contains(t, text(t, s.call(t, "noor", bottool.ListInbox, map[string]any{})), "the plan")
}
