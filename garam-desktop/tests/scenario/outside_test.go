package scenario_test

import (
	"context"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// oneRequest is garam's webhooks holding the requests sent to it until
// they are taken.
type oneRequest struct {
	automation.Webhooks
	waiting []automation.Request
}

func (o *oneRequest) Put(context.Context, string, string) (string, string, error) {
	return "https://garam.test/v1/webhooks/0f", "the-signing-secret", nil
}

func (o *oneRequest) Hooks(context.Context) (map[string]automation.Hook, error) {
	return nil, nil
}

func (o *oneRequest) Requests(context.Context) ([]automation.Request, error) { return o.waiting, nil }

func (o *oneRequest) Take(context.Context, string) error {
	o.waiting = nil
	return nil
}

type recorded struct{}

func (recorded) Record(_ context.Context, name string) (string, error) {
	return "grn:/iam/bot/" + name, nil
}

func TestOutsideRequest_AConfinedBotDoesItAndItsAnswerReachesTheOwnersChat(t *testing.T) {
	s := beginWith(t, func(p *app.HubParts) { p.Errands = noErrands{} })
	ctx := t.Context()
	// The place keeps no login for codex, so it runs on a key.
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "mira", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	_, err = s.hub.Participants.SetEngine(ctx, "mira", "codex")
	require.NoError(t, err)
	garam := &oneRequest{}
	app.ConnectRequests(s.hub, "pc-1", garam, recorded{})
	made, err := s.hub.Automations.Create(ctx, automation.Draft{
		Spec:        automation.Spec{Bot: "mira", Webhook: true, On: true},
		Instruction: "Say what was pushed.",
	})
	require.NoError(t, err)
	_, err = s.hub.Automations.Hook(ctx, made.ID)
	require.NoError(t, err)
	garam.waiting = []automation.Request{{ID: "r-1", Automation: made.ID, Event: "push", Body: "three commits", ReceivedAt: time.Now()}}

	waits, err := s.hub.Automations.Fetch(ctx)
	require.NoError(t, err)
	require.False(t, waits)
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

	assert.NotEqual(t, "mira", task.bot, "the request reached a confined Bot")
	assert.Contains(t, task.content, "Say what was pushed.")
	assert.Contains(t, task.content, "> three commits")
	require.NoError(t, s.daemon.StartMessageTask(task.bot, "work", task.id))
	require.NoError(t, s.daemon.FinishMessage(task.bot, task.id, v1alpha1.OutcomeDone, "Three commits were pushed."))
	s.deliver(t)

	chat, err := s.hub.Messages.Conversation(ctx, participant.OwnerID, "mira")
	require.NoError(t, err)
	require.Len(t, chat, 2)
	assert.Empty(t, chat[1].Outside)
	assert.Equal(t, "Three commits were pushed.", chat[1].Body)
	assert.Empty(t, s.daemon.fresh("mira"))
}
