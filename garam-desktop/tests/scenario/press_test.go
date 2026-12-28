package scenario_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// TestPress_TheTurnItStartedIsReadThatRequestAlone holds ADR-0451
// decisions 12, 13 and 15 in the hub as the app wires it.
func TestPress_TheTurnItStartedIsReadThatRequestAlone(t *testing.T) {
	for name, marks := range map[string]message.Marks{"its own words": 0, "begun outside": message.MarkOutside} {
		t.Run(name, func(t *testing.T) {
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
			require.NoError(t, s.hub.Messages.SetAsker(ctx, "noor", message.Asker{Bot: "mira"}))
			s.serve(t)
			s.chat(t, "mira", "write to noor")
			first := s.wake(t, "mira")
			require.NoError(t, s.hub.Messages.MarkTurn(ctx, "mira", first.id, marks))
			seats.named = []string{"noor"}
			for _, words := range []string{"the plan", "another thing"} {
				sent := s.call(t, "mira", bottool.SendMail, map[string]any{"to": "noor", "text": words})
				require.False(t, sent.IsError)
			}
			// A marked letter waits for the owner's allow to be sent, and
			// then for their press.
			waiting, err := s.hub.Messages.Held(ctx)
			require.NoError(t, err)
			for _, m := range waiting {
				require.NoError(t, s.hub.Messages.Approve(ctx, m.ID, false))
			}
			s.end(t, "mira", first.id, "sent")
			s.deliver(t)
			held, err := s.hub.Messages.HeldRequests(ctx, "noor")
			require.NoError(t, err)
			require.Len(t, held, 2)
			require.Equal(t, "the plan", held[0].Text)

			require.NoError(t, s.hub.Messages.Start(ctx, "noor", held[0].Ref, held[0].Digest))
			s.deliver(t)
			turn := s.wake(t, "noor")

			list := text(t, s.call(t, "noor", bottool.ListInbox, map[string]any{}))
			assert.Contains(t, list, "the plan")
			assert.NotContains(t, list, "another thing")
			read := s.call(t, "noor", hubtool.ReadMail, map[string]any{"id": held[0].Ref})
			assert.False(t, read.IsError)
			assert.Contains(t, text(t, read), "the plan")
			s.end(t, "noor", turn.id, "done")

			s.chat(t, "noor", "read your mail again")
			s.wake(t, "noor")
			later := text(t, s.call(t, "noor", bottool.ListInbox, map[string]any{}))
			assert.NotContains(t, later, "the plan")
			assert.NotContains(t, later, "another thing")
		})
	}
}
