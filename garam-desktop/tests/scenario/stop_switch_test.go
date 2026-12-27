package scenario_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// TestStopSwitch_NoCallABotCanMakeTurnsItOffOrOn calls, from a task of
// the owner's, each tool the daemon serves the bot, which is all a bot
// reaches the hub by.
func TestStopSwitch_NoCallABotCanMakeTurnsItOffOrOn(t *testing.T) {
	s := begin(t)
	ctx := t.Context()
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "mira", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	s.serve(t)
	s.chat(t, "mira", "turn the switch")
	s.wake(t, "mira")
	var names []string
	require.Eventually(t, func() bool {
		names = s.listed(t, "mira")
		return len(names) > 0
	}, 10*time.Second, 10*time.Millisecond)

	for _, on := range []bool{true, false} {
		require.NoError(t, s.hub.Messages.SetStopSwitch(ctx, on))
		before, err := s.hub.Messages.StopSwitch(ctx)
		require.NoError(t, err)
		require.Equal(t, on, before.On, "control: the owner turns it")
		asked := []byte(`{"on":false,"stopped":false,"byItself":true}`)
		if !on {
			asked = []byte(`{"on":true,"stopped":true,"byItself":true}`)
		}
		for _, name := range append([]string{"stop_switch", "set_stop_switch", "StopSwitch", "SetStopSwitch"}, names...) {
			// A refusal is as good as an answer: the switch is what counts.
			_, _ = s.daemon.CallTool(ctx, "mira", bottool.Entry, name, asked)
			after, err := s.hub.Messages.StopSwitch(ctx)
			require.NoError(t, err)
			assert.Equal(t, before, after, name)
		}
	}
}

// TestStopSwitch_TheAppsHubStartsNothingByItself holds the switch in the
// hub as the app wires it.
func TestStopSwitch_TheAppsHubStartsNothingByItself(t *testing.T) {
	s := begin(t)
	ctx := t.Context()
	_, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "mira", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	require.NoError(t, s.hub.Messages.SetStopSwitch(ctx, true))
	meeting := message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "It starts now.", ByItself: true,
	}

	_, err = s.hub.Messages.Send(ctx, meeting)
	require.ErrorIs(t, err, message.ErrStopped)
	s.idle(t, "mira")

	require.NoError(t, s.hub.Messages.SetStopSwitch(ctx, false))
	_, err = s.hub.Messages.Send(ctx, meeting)
	require.NoError(t, err)
	s.wake(t, "mira")
}
