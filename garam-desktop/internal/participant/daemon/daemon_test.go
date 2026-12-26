package daemon_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serve starts the reference daemon on a socket the environment names,
// in a directory short enough for a socket's path.
func serve(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "hub-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	api := reference.New(reference.Options{Admitted: []int{os.Getuid()}})
	server := &http.Server{Handler: api.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

func TestDeclare_WritesTheBotAndRefusesAHeldName(t *testing.T) {
	serve(t)
	client := place.New(nil)
	bots := daemon.New(client)
	declaration := participant.Declaration{
		Name: "mira", Role: "Lead", Soul: "Calm and exact.", Instructions: "You lead.", Harness: "claude-code",
	}

	require.NoError(t, bots.Declare(t.Context(), declaration))

	got, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, place.Definition{Role: "Lead", Soul: "Calm and exact.", Instructions: "You lead.", Harness: "claude-code"},
		got.Settings.Definition)
	assert.Equal(t, place.StandardClass, got.Settings.Environment.Size)
	assert.Equal(t, declared.LifetimeBot, got.Settings.Environment.Files)
	assert.ErrorIs(t, bots.Declare(t.Context(), declaration), participant.ErrTaken)

	held, err := bots.Holds(t.Context(), declaration)
	require.NoError(t, err)
	assert.True(t, held)
	declaration.Instructions = "Another's."
	held, err = bots.Holds(t.Context(), declaration)
	require.NoError(t, err)
	assert.False(t, held)
}

func TestHolds_KnowsItsOwnBotAfterAnEdit(t *testing.T) {
	serve(t)
	client := place.New(nil)
	bots := daemon.New(client)
	declaration := participant.Declaration{
		Name: "mira", ID: "d1", Role: "Lead", Instructions: "You lead.", Harness: "claude-code",
	}
	require.NoError(t, bots.Declare(t.Context(), declaration))
	got, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	edited := got.Settings
	edited.Definition.Instructions = "You follow."
	require.NoError(t, client.UpdateBot(t.Context(), "mira", edited))

	held, err := bots.Holds(t.Context(), declaration)
	require.NoError(t, err)
	assert.True(t, held)
	declaration.ID = "d2"
	held, err = bots.Holds(t.Context(), declaration)
	require.NoError(t, err)
	assert.False(t, held)
}

func TestSetHarness_MovesTheBotAndKeepsWhatElseItDeclares(t *testing.T) {
	serve(t)
	client := place.New(nil)
	bots := daemon.New(client)
	declaration := participant.Declaration{
		Name: "mira", Role: "Lead", Instructions: "You lead.", Harness: "claude-code",
		Internet: []string{"api.anthropic.com", "example.com"}, SessionFiles: true,
	}
	require.NoError(t, bots.Declare(t.Context(), declaration))
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, bots.SetHarness(t.Context(), "mira", "codex", []string{"example.com", "api.openai.com"}))

	got, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	want := before.Settings
	want.Definition.Harness = "codex"
	want.Environment.Internet = []string{"api.anthropic.com", "example.com", "api.openai.com"}
	assert.Equal(t, want, got.Settings,
		"the instructions and the home stay, and only the hosts it lacked are added")
	assert.False(t, got.Stopped, "a Bot that ran runs again")
	assert.Equal(t, before.DeclaredAs(), got.DeclaredAs())
}

func TestDeclare_KeepsTheModelItIsGiven(t *testing.T) {
	serve(t)
	client := place.New(nil)
	bots := daemon.New(client)
	declaration := participant.Declaration{
		Name: "mira", Role: "Lead", Instructions: "You lead.", Harness: "claude-code", Model: "claude-opus-5-5",
	}

	require.NoError(t, bots.Declare(t.Context(), declaration))

	got, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "claude-opus-5-5", got.Settings.Definition.Model)
	held, err := bots.Holds(t.Context(), declaration)
	require.NoError(t, err)
	assert.True(t, held)
	declaration.Model = "claude-haiku-5-5"
	held, err = bots.Holds(t.Context(), declaration)
	require.NoError(t, err)
	assert.False(t, held, "a Bot of another model is another definition")
}

func TestSetModel_ChangesTheModelAndKeepsWhatElseItDeclares(t *testing.T) {
	serve(t)
	client := place.New(nil)
	bots := daemon.New(client)
	require.NoError(t, bots.Declare(t.Context(), participant.Declaration{
		Name: "mira", Role: "Lead", Instructions: "You lead.", Harness: "claude-code",
		Internet: []string{"api.anthropic.com"}, SessionFiles: true,
	}))
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, bots.SetModel(t.Context(), "mira", "claude-sonnet-5-5"))

	got, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	want := before.Settings
	want.Definition.Model = "claude-sonnet-5-5"
	assert.Equal(t, want, got.Settings)
	assert.False(t, got.Stopped, "a Bot that ran runs again")

	require.NoError(t, bots.SetModel(t.Context(), "mira", ""))
	got, err = client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, before.Settings, got.Settings, "no model is the engine's own")
}

func TestSetModel_OfABotThePlaceDoesNotHoldIsRefused(t *testing.T) {
	serve(t)

	err := daemon.New(place.New(nil)).SetModel(t.Context(), "nobody", "claude-opus-5-5")

	assert.Error(t, err)
}

func TestSetHarness_DropsTheModelOfTheEngineItLeft(t *testing.T) {
	serve(t)
	client := place.New(nil)
	bots := daemon.New(client)
	require.NoError(t, bots.Declare(t.Context(), participant.Declaration{
		Name: "mira", Role: "Lead", Instructions: "You lead.", Harness: "claude-code", Model: "claude-opus-5-5",
		Internet: []string{"api.anthropic.com"},
	}))

	require.NoError(t, bots.SetHarness(t.Context(), "mira", "codex", []string{"api.openai.com"}))

	got, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "codex", got.Settings.Definition.Harness)
	assert.Empty(t, got.Settings.Definition.Model, "a model is one engine's name")
}

func TestDeclare_DeclaresASandboxedBotAsRequiringASandbox(t *testing.T) {
	serve(t)
	client := place.New(nil)
	bots := daemon.New(client)

	for name, sandboxed := range map[string]bool{"mira": true, "noor": false} {
		require.NoError(t, bots.Declare(t.Context(), participant.Declaration{
			ID: "d-" + name, Name: name, Role: "Lead", Instructions: "You lead.",
			Harness: "claude-code", Sandboxed: sandboxed,
		}))
		got, err := client.Describe(t.Context(), name)
		require.NoError(t, err)
		assert.Equal(t, sandboxed, got.RequiresSandbox())
		assert.Equal(t, "d-"+name, got.DeclaredAs())
	}
}
