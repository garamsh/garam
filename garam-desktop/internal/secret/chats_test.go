package secret_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// chatsOf answers chats, and fails with *fails where that is set.
func chatsOf(chats map[string][]string, fails *error) secret.Option {
	return secret.WithChats(func(context.Context) (map[string][]string, error) { return chats, *fails })
}

func TestFollowSides_GivesAChatsSideBotItsBotsSecretsWithAStandInOfItsOwn(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	var fails error
	secrets, _ := withGateway(t, g, chatsOf(map[string][]string{"ann": {"chat-1"}, "bo": {"chat-2"}}, &fails))
	key := github(t, secrets, "ann")

	bound, err := secrets.Bindings(t.Context())
	require.NoError(t, err)
	require.Len(t, bound["chat-1"], 1)
	assert.Equal(t, secret.StandIn(key.ID, "chat-1"), bound["chat-1"][0].Placeholder)
	assert.NotEqual(t, bound["ann"][0].Placeholder, bound["chat-1"][0].Placeholder)
	assert.Empty(t, bound["chat-2"], "a chat of another bot")
	assert.Contains(t, g.held, secret.GatewayName(key.ID, "chat-1"))
	assert.Equal(t, []string{"chat-1"}, g.errands["ann"], "reaches its bot's model")
}

func TestTakeBack_TakesAChatsCopyAtOnce(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	var fails error
	secrets, _ := withGateway(t, g, chatsOf(map[string][]string{"ann": {"chat-1"}}, &fails))
	key := github(t, secrets, "ann")
	require.Contains(t, g.held, secret.GatewayName(key.ID, "chat-1"))

	require.NoError(t, secrets.TakeBack(t.Context(), key.ID, "ann"))

	assert.NotContains(t, g.held, secret.GatewayName(key.ID, "chat-1"))
}

func TestFollowSides_ChangesNothingWhereTheChatsCannotBeTold(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	var fails error
	secrets, _ := withGateway(t, g, chatsOf(map[string][]string{"ann": {"chat-1"}}, &fails))
	github(t, secrets, "ann")

	fails = errors.New("the database is gone")

	require.ErrorIs(t, secrets.FollowSides(t.Context()), fails)
}

// A start with the keyring locked forgets the copies that may not stay,
// and a chat's stays as its bot's does.
func TestSyncGateway_KeepsAChatsCopyWhileTheKeyringIsLocked(t *testing.T) {
	open, k, _ := restartable(t)
	g := &gateway{held: map[string]kept{}}
	var fails error
	chats := chatsOf(map[string][]string{"ann": {"chat-1"}}, &fails)
	before := open(g, chats)
	key := github(t, before, "ann")
	require.NoError(t, before.FollowSides(t.Context()))

	k.locked, g.earlier = true, true
	require.ErrorIs(t, open(g, chats).SyncGateway(t.Context()), secret.ErrKeyringLocked)

	assert.Contains(t, g.held, secret.GatewayName(key.ID, "chat-1"))
}

// A worker that is lent nothing holds up no chat's turn.
func TestFollowChats_IsNotHeldUpByAWorkerLentNothing(t *testing.T) {
	secrets, _, _, w, added := lending(t)
	w.all = []secret.SideUse{working("", "ann", added.ID)}
	require.Error(t, secrets.FollowSides(t.Context()), "the control")

	assert.NoError(t, secrets.FollowChats(t.Context()))
}

// [safety] A chat whose secrets could not follow is told why.
func TestFollowChats_SaysTheKeyringIsLocked(t *testing.T) {
	secrets, _, k, w, _ := lending(t)
	w.all, k.locked = nil, true

	assert.ErrorIs(t, secrets.FollowChats(t.Context()), secret.ErrKeyringLocked)
}
