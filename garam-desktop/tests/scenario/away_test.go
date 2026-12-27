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

// TestAway_NothingThatBeganOnAnotherDeviceReachesABotWithoutIsolation
// holds ADR-0457 decision 22 in the hub as the app wires it.
func TestAway_NothingThatBeganOnAnotherDeviceReachesABotWithoutIsolation(t *testing.T) {
	on := false
	s := beginWith(t, func(p *app.HubParts) { p.Seats = developing{SeatPlace: p.Daemon, on: &on} })
	for _, name := range []string{"mira", "noor"} {
		_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: name, SOUL: "You help."})
		require.NoError(t, err)
	}
	require.NoError(t, s.hub.Messages.SetWakesFromBots(t.Context(), "noor", false))
	s.serve(t)
	away := func(body string) message.Message {
		m, err := s.hub.Messages.Send(t.Context(), message.Draft{
			Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: body, Own: true, Marks: message.MarkAway,
		})
		require.NoError(t, err)
		return m
	}
	asked := away("write to noor")
	first := s.wake(t, "mira")
	require.Equal(t, asked.ID, first.id)
	sent := s.call(t, "mira", bottool.SendMail, map[string]any{"to": "noor", "text": "the plan"})
	require.False(t, sent.IsError, text(t, sent))
	s.end(t, "mira", first.id, "sent")

	on = true
	away("and again")
	s.idle(t, "mira")
	s.chat(t, "noor", "read your mail")
	s.wake(t, "noor")
	listed := s.call(t, "noor", bottool.ListInbox, map[string]any{})
	require.False(t, listed.IsError, text(t, listed))
	assert.NotContains(t, text(t, listed), "the plan")
	assert.Contains(t, text(t, listed), "it began on another of your owner's devices")
}
