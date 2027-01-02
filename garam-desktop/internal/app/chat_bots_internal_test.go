package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// chatPlaces is a place that holds the chats declared at it.
type chatPlaces struct {
	sandboxed bool
	err       error
	declared  []string
	started   []string
	sides     []place.Side
	deleted   []string
}

func (d *chatPlaces) ThroughGateway(context.Context, string) (bool, error) { return d.sandboxed, nil }

func (d *chatPlaces) DeclareChat(_ context.Context, name, of string) error {
	if d.err == nil {
		d.declared = append(d.declared, name+" of "+of)
	}
	return d.err
}

func (d *chatPlaces) Start(_ context.Context, name string) (place.Bot, error) {
	d.started = append(d.started, name)
	return place.Bot{}, nil
}

func (d *chatPlaces) SidesOf(_ context.Context, bot string) ([]place.Side, error) {
	of := []place.Side{}
	for _, side := range d.sides {
		if side.Of == bot {
			of = append(of, side)
		}
	}
	return of, nil
}

func (d *chatPlaces) RestSide(_ context.Context, name string) (bool, error) {
	return true, d.err
}

func (d *chatPlaces) DeleteSide(_ context.Context, name string) error {
	d.deleted = append(d.deleted, name)
	return nil
}

// chatsOf is chatBots over d for a bot that stands as standing, and what
// it has been followed and made ready by.
func chatsOf(d *chatPlaces, standing permission.Standing) (*chatBots, *[]string) {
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
	d := &chatPlaces{sandboxed: true}
	chats, done := chatsOf(d, permission.StandingNone)

	apart, err := chats.apart(t.Context(), "chat-1", "ada")

	require.NoError(t, err)
	assert.True(t, apart)
	assert.Equal(t, []string{"chat-1 of ada"}, d.declared)
	assert.Equal(t, []string{"secrets", "tools of ada on chat-1"}, *done)
	assert.Equal(t, []string{"chat-1"}, d.started)
}

// [safety] Only a bot of this PC that no organization registered and that
// runs in the host sandbox has a chat run apart.
func TestChatBots_DeclaresNoChatForAnyOtherBot(t *testing.T) {
	for name, c := range map[string]struct {
		place    *chatPlaces
		standing permission.Standing
	}{
		"registered":    {&chatPlaces{sandboxed: true}, permission.StandingActive},
		"left":          {&chatPlaces{sandboxed: true}, permission.StandingLeft},
		"no sandbox":    {&chatPlaces{}, permission.StandingNone},
		"an old daemon": {&chatPlaces{sandboxed: true, err: place.ErrUnsupported}, permission.StandingNone},
		"no such bot":   {&chatPlaces{sandboxed: true, err: place.ErrNotFound}, permission.StandingNone},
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
	chats, _ := chatsOf(&chatPlaces{sandboxed: true, err: place.ErrUnreachable}, permission.StandingNone)

	_, err := chats.apart(t.Context(), "chat-1", "ada")

	assert.ErrorIs(t, err, message.ErrUnreachable)
}

// [safety] A chat that could not be given its bot's secrets takes no turn.
func TestChatBots_GivesNoTurnWhereTheSecretsDoNotFollow(t *testing.T) {
	chats, _ := chatsOf(&chatPlaces{sandboxed: true}, permission.StandingNone)
	chats.follow = func(context.Context) error { return errors.New("the gateway is gone") }

	apart, err := chats.apart(t.Context(), "chat-1", "ada")

	assert.Error(t, err)
	assert.False(t, apart)
}

// [safety] A chat that could not be given its tools takes no turn, and one
// whose keys cannot be read now says so.
func TestChatBots_GivesNoTurnWithoutItsToolsOrItsKeys(t *testing.T) {
	d := &chatPlaces{sandboxed: true}
	chats, _ := chatsOf(d, permission.StandingNone)
	chats.ready = func(context.Context, string, string) error { return errors.New("no list was put") }

	apart, err := chats.apart(t.Context(), "chat-1", "ada")

	assert.Error(t, err)
	assert.False(t, apart)

	chats, _ = chatsOf(d, permission.StandingNone)
	chats.follow = func(context.Context) error { return secret.ErrKeyringLocked }

	_, err = chats.apart(t.Context(), "chat-1", "ada")

	assert.ErrorIs(t, err, message.ErrKeysUnread)
	assert.Empty(t, d.started)
}

// [safety] Only a bot whose chats run apart has its side Bots given what it
// holds.
func TestChatBots_GivesOnlyTheChatsThatRunApartWhatTheirBotHolds(t *testing.T) {
	for name, c := range map[string]struct {
		sandboxed bool
		standing  permission.Standing
		want      map[string][]string
	}{
		"apart":      {true, permission.StandingNone, map[string][]string{"ada": {"chat-1"}}},
		"no sandbox": {false, permission.StandingNone, map[string][]string{}},
		"registered": {true, permission.StandingActive, map[string][]string{}},
	} {
		chats, _ := chatsOf(&chatPlaces{sandboxed: c.sandboxed}, c.standing)
		chats.rows = func(context.Context) (map[string][]string, error) {
			return map[string][]string{"ada": {"chat-1"}}, nil
		}

		got, err := chats.sides(t.Context())

		require.NoError(t, err, name)
		assert.Equal(t, c.want, got, name)
	}
}

func TestChatBots_SweepsTheSideBotsOfChatsThatAreGone(t *testing.T) {
	d := &chatPlaces{sides: []place.Side{
		{Name: "chat-1", Of: "ada", Kind: place.SideChat},
		{Name: "chat-2", Of: "ada", Kind: place.SideChat},
		{Name: "w1", Of: "ada", Kind: place.SideWorker},
	}}
	chats, done := chatsOf(d, permission.StandingNone)
	chats.bots = func(context.Context) ([]string, error) { return []string{"ada"}, nil }
	chats.rows = func(context.Context) (map[string][]string, error) {
		return map[string][]string{"ada": {"chat-1"}}, nil
	}

	require.NoError(t, chats.sweep(t.Context()))

	assert.Equal(t, []string{"chat-2"}, d.deleted)
	assert.Equal(t, []string{"secrets"}, *done)
}

// servePlace serves the reference daemon where the place client looks.
func servePlace(t *testing.T) *reference.Server {
	t.Helper()
	dir, err := os.MkdirTemp("", "chats-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	server := &http.Server{Handler: daemon.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return daemon
}

// A side Bot written anew after its bot changed is stopped for the write,
// and takes the chat's next turn all the same.
func TestChatBots_AChatGoesOnAfterItsBotChanged(t *testing.T) {
	daemon := servePlace(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	})
	require.NoError(t, err)
	chats, _ := chatsOf(&chatPlaces{}, permission.StandingNone)
	chats.place = client
	turn := func(id string) {
		t.Helper()
		apart, err := chats.apart(t.Context(), "chat-1", "mira")
		require.NoError(t, err)
		require.True(t, apart)
		require.NoError(t, client.GiveMessage(t.Context(), "chat-1", id, v1alpha1.NewMessage{Content: "work"}))
		require.NoError(t, daemon.StartMessageTask("chat-1", "work", id))
		require.NoError(t, daemon.FinishMessage("chat-1", id, v1alpha1.OutcomeDone, ""))
		require.NoError(t, daemon.EndTask("chat-1", v1alpha1.OutcomeDone, nil, 0))
	}

	turn("m1")
	require.NoError(t, client.SetSoul(t.Context(), "mira", "another soul"))
	turn("m2")
}
