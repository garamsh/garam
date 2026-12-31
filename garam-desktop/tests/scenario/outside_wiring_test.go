package scenario_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	outsidesqlite "github.com/garamsh/garam/garam-desktop/internal/outside/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// noErrands is a garam with no errand for this PC.
type noErrands struct{ errand.Garam }

func (noErrands) List(context.Context) ([]errand.Errand, error) { return nil, nil }

func (noErrands) Bots(context.Context) ([]errand.OwnBot, error) { return nil, nil }

func TestOutsideRequest_TheAppsHubKeepsItFromTheOwnersBot(t *testing.T) {
	unisolated := false
	s := beginWith(t, func(p *app.HubParts) {
		p.Errands = noErrands{}
		p.Seats = developing{SeatPlace: p.Daemon, on: &unisolated}
	})
	ctx := t.Context()
	// The place keeps no login for codex, so it runs on a key.
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "mira", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	_, err = s.hub.Participants.SetEngine(ctx, "mira", "codex")
	require.NoError(t, err)
	draft := automation.Draft{
		Spec: automation.Spec{
			Bot: "mira", Schedule: &automation.Schedule{Every: automation.EveryDay, At: "09:00"}, On: true,
			Allow: automation.Allow{Outputs: []string{"mail"}},
		},
		Instruction: "Say what was pushed.",
	}
	made, err := s.hub.Automations.Create(ctx, draft)
	require.NoError(t, err)
	_, err = s.hub.Messages.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: draft.Instruction,
		Automation: made.ID, Outside: "three commits",
	})
	require.NoError(t, err)

	var task given
	require.Eventually(t, func() bool {
		s.deliver(t)
		s.daemon.mu.Lock()
		defer s.daemon.mu.Unlock()
		if len(s.daemon.given) == 0 {
			return false
		}
		task = s.daemon.given[0]
		return true
	}, 10*time.Second, 10*time.Millisecond)
	require.NotEqual(t, "mira", task.bot, "the request reached a confined Bot")
	require.NoError(t, s.daemon.StartMessageTask(task.bot, "work", task.id))

	s.serve(t)
	named := s.call(t, task.bot, "name_work", map[string]string{"name": "Pushed commits"})
	assert.False(t, named.IsError, "a call it may make is made as its owner's bot: %s", text(t, named))
	// Its owner's bot runs without isolation by now.
	unisolated = true
	withheld := s.call(t, task.bot, "name_work", map[string]string{"name": "Pushed commits"})
	assert.True(t, withheld.IsError, "%s", text(t, withheld))
	unisolated = false
	// The automation allows mail no longer, and the Bot's list still
	// holds it.
	draft.Spec.Allow = automation.Allow{}
	_, err = s.hub.Automations.Change(ctx, made.ID, draft)
	require.NoError(t, err)
	refused := s.call(t, task.bot, "send_mail", map[string]string{"to": "owner", "text": "hi"})
	assert.True(t, refused.IsError)
	assert.Contains(t, text(t, refused), "not one this work may call")
	assert.Empty(t, s.daemon.fresh("mira"), "the owner's bot was given nothing")

	// A start of the app removes the confined Bot of a task that is gone.
	records := outsidesqlite.New(s.db)
	require.NoError(t, records.Add(ctx, outside.Record{Message: "gone", Name: "errand-gone", Bot: "mira"}))
	s.hub.SweepRequests(ctx)
	_, held, err := records.Named(ctx, "errand-gone")
	require.NoError(t, err)
	assert.False(t, held)
}
