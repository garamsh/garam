package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// declaring is a place that holds the chats declared at it.
type declaring struct {
	sandboxed bool
	err       error
	declared  []string
}

func (d *declaring) ThroughGateway(context.Context, string) (bool, error) { return d.sandboxed, nil }

func (d *declaring) DeclareChat(_ context.Context, name, of string) error {
	if d.err == nil {
		d.declared = append(d.declared, name+" of "+of)
	}
	return d.err
}

// chatsOf is chatBots over d for a bot that stands as standing, and what
// it has been followed and made ready by.
func chatsOf(d *declaring, standing permission.Standing) (*chatBots, *[]string) {
	var done []string
	return &chatBots{
		standing: func(context.Context, string) (permission.Standing, error) { return standing, nil },
		place:    d,
		follow: func(context.Context) error {
			done = append(done, "secrets")
			return nil
		},
		ready: func(_ context.Context, side, bot string) error {
			done = append(done, "tools of "+bot+" on "+side)
			return nil
		},
	}, &done
}

func TestChatBots_DeclaresAChatAndGivesItWhatItsBotHas(t *testing.T) {
	d := &declaring{sandboxed: true}
	chats, done := chatsOf(d, permission.StandingNone)

	apart, err := chats.apart(t.Context(), "chat-1", "ada")

	require.NoError(t, err)
	assert.True(t, apart)
	assert.Equal(t, []string{"chat-1 of ada"}, d.declared)
	assert.Equal(t, []string{"secrets", "tools of ada on chat-1"}, *done)
}

// [safety] Only a bot of this PC that no organization registered and that
// runs in the host sandbox has a chat run apart.
func TestChatBots_DeclaresNoChatForAnyOtherBot(t *testing.T) {
	for name, c := range map[string]struct {
		place    *declaring
		standing permission.Standing
	}{
		"registered":    {&declaring{sandboxed: true}, permission.StandingActive},
		"left":          {&declaring{sandboxed: true}, permission.StandingLeft},
		"no sandbox":    {&declaring{}, permission.StandingNone},
		"an old daemon": {&declaring{sandboxed: true, err: place.ErrUnsupported}, permission.StandingNone},
		"no such bot":   {&declaring{sandboxed: true, err: place.ErrNotFound}, permission.StandingNone},
	} {
		chats, done := chatsOf(c.place, c.standing)

		apart, err := chats.apart(t.Context(), "chat-1", "ada")

		require.NoError(t, err, name)
		assert.False(t, apart, name)
		assert.Empty(t, c.place.declared, name)
		assert.Empty(t, *done, name)
	}
}

func TestChatBots_WaitsForADaemonItCannotReach(t *testing.T) {
	chats, _ := chatsOf(&declaring{sandboxed: true, err: place.ErrUnreachable}, permission.StandingNone)

	_, err := chats.apart(t.Context(), "chat-1", "ada")

	assert.ErrorIs(t, err, message.ErrUnreachable)
}

// [safety] A chat that could not be given its bot's secrets takes no turn.
func TestChatBots_GivesNoTurnWhereTheSecretsDoNotFollow(t *testing.T) {
	chats, _ := chatsOf(&declaring{sandboxed: true}, permission.StandingNone)
	chats.follow = func(context.Context) error { return errors.New("the gateway is gone") }

	apart, err := chats.apart(t.Context(), "chat-1", "ada")

	assert.Error(t, err)
	assert.False(t, apart)
}
