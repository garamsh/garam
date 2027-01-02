package app_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// The page reads the answer, not an error's words, to offer a stop now.
func TestStop_AnswersThatADaemonTooOldToWaitWasNotAsked(t *testing.T) {
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.1.0"}]}`))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	answer, err := app.NewPlaceService(place.New(nil), nil, nil, nil).Stop(t.Context(), "mira", place.StopAfterCurrent)

	require.NoError(t, err)
	assert.True(t, answer.AfterCurrentUnsupported)
}

// serveDaemon serves handler on a socket of its own, which the client
// then reaches.
func serveDaemon(t *testing.T, status int, body string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

func listing(t *testing.T) app.Listing {
	t.Helper()
	got, err := app.NewPlaceService(place.New(nil), nil, nil, nil).Bots(t.Context())
	require.NoError(t, err)
	return got
}

// The detail reaches the page, which is told no socket path
// (ADR-0202 decision 2).
func TestBots_AnswersADaemonThatIsNotThereAsDown(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))

	got := listing(t)

	assert.Equal(t, app.ListingDown, got.State)
	assert.NotEmpty(t, got.Detail)
	assert.NotContains(t, got.Detail, "none.sock")
}

func TestBots_NamesTheAccountTheDaemonDoesNotAdmit(t *testing.T) {
	serveDaemon(t, http.StatusForbidden, `{"error":"forbidden_peer","message":"not admitted"}`)
	account, err := user.Current()
	require.NoError(t, err)

	got := listing(t)

	assert.Equal(t, app.ListingNotAdmitted, got.State)
	assert.Equal(t, account.Username, got.User)
}

func TestBots_NamesTheAccountTheSocketRefuses(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root passes a socket's mode")
	}
	serveDaemon(t, http.StatusOK, `{}`)
	require.NoError(t, os.Chmod(os.Getenv(v1alpha1.SocketEnv), 0))

	assert.Equal(t, app.ListingNotAdmitted, listing(t).State)
}

func TestBots_AnswersWhichSideOfAnUnsupportedReleaseIsBehind(t *testing.T) {
	for release, daemonOlder := range map[string]bool{"0.0.9": true, "1.0.0": false} {
		t.Run(release, func(t *testing.T) {
			serveDaemon(t, http.StatusOK, `{"versions":[{"version":"v1alpha1","specRelease":"`+release+`"}]}`)

			got := listing(t)

			assert.Equal(t, app.ListingUnsupported, got.State)
			assert.Equal(t, daemonOlder, got.DaemonOlder)
		})
	}
}

// serveReference serves garam-bot's reference daemon on a socket the
// client reaches, as the place's own would be.
func serveReference(t *testing.T) *reference.Server {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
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

func TestBotForms_CreateChangeAndDeleteABotThroughTheService(t *testing.T) {
	serveReference(t)
	service := app.NewPlaceService(place.New(nil), nil, nil, nil)
	form := place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}

	require.NoError(t, service.CreateBot(t.Context(), "mira", form))
	require.ErrorIs(t, service.CreateBot(t.Context(), "mira", form), place.ErrExists)
	form.Definition.Role = "Engineer"
	_, err := service.UpdateBot(t.Context(), "mira", form)
	require.NoError(t, err)
	read, err := service.Settings(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "Engineer", read.Settings.Definition.Role)
	deleted, err := service.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{})

	require.NoError(t, err)
	assert.True(t, deleted.Deleted)
	assert.Empty(t, listing(t).Bots)
}

func TestDaemon_AnswersTheDaemonsReleaseAndProviders(t *testing.T) {
	serveReference(t)

	got, err := app.NewPlaceService(place.New(nil), nil, nil, nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.Equal(t, app.ListingRead, got.State)
	assert.Equal(t, "reference", got.Status.Version)
	assert.Equal(t, v1alpha1.PlacePC, got.Status.Kind)
	assert.NotNil(t, got.Status.Providers)
}

func TestDaemon_AnswersADaemonThatIsNotThereAsDown(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))

	got, err := app.NewPlaceService(place.New(nil), nil, nil, nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.Equal(t, app.ListingDown, got.State)
	assert.NotEmpty(t, got.Detail)
}

func TestDaemon_NamesTheAccountTheDaemonDoesNotAdmit(t *testing.T) {
	serveDaemon(t, http.StatusForbidden, `{"error":"forbidden_peer","message":"not admitted"}`)

	got, err := app.NewPlaceService(place.New(nil), nil, nil, nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.Equal(t, app.ListingNotAdmitted, got.State)
	assert.NotEmpty(t, got.User)
}

func TestDaemon_AnswersWhichSideOfAnUnsupportedReleaseIsBehind(t *testing.T) {
	serveDaemon(t, http.StatusOK, `{"versions":[{"version":"v1alpha1","specRelease":"0.0.9"}]}`)

	got, err := app.NewPlaceService(place.New(nil), nil, nil, nil).Daemon(t.Context())

	require.NoError(t, err)
	assert.Equal(t, app.ListingUnsupported, got.State)
	assert.True(t, got.DaemonOlder)
}

// pauses keeps what it was told of the bots.
type pauses struct{ told []string }

func (p *pauses) Paused(bot string) { p.told = append(p.told, "paused "+bot) }
func (p *pauses) Touch()            { p.told = append(p.told, "touch") }

func TestPlaceService_TellsWhatGoesOnForABotThatItWasPausedOrStarted(t *testing.T) {
	serveReference(t)
	told := &pauses{}
	service := app.NewPlaceService(place.New(nil), nil, nil, nil, app.WithPauses(told))
	require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))
	told.told = nil
	_, err := service.Stop(t.Context(), "mira", place.StopNow)
	require.NoError(t, err)
	_, err = service.Start(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"paused mira", "touch"}, told.told)

	_, err = service.Stop(t.Context(), "nobody", place.StopNow)
	require.Error(t, err)
	_, err = service.Start(t.Context(), "nobody")
	require.Error(t, err)
	assert.Len(t, told.told, 2, "nothing is told of what did not happen")
}

func TestBots_SaysWhichHaveNoTokensOfTheirKeyLeft(t *testing.T) {
	serveReference(t)
	var fails error
	service := app.NewPlaceService(place.New(nil), nil, nil, nil, app.WithSpent(func(context.Context) (map[string]bool, error) {
		return map[string]bool{"mira": true}, fails
	}))
	for _, name := range []string{"mira", "noah"} {
		require.NoError(t, service.CreateBot(t.Context(), name, place.Settings{
			Definition:  place.Definition{Role: "Lead", Harness: "claude-code"},
			Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
		}))
	}
	spent := func() map[string]bool {
		listing, err := service.Bots(t.Context())
		require.NoError(t, err)
		out := map[string]bool{}
		for _, b := range listing.Bots {
			out[b.Name] = b.KeySpent
		}
		return out
	}
	assert.Equal(t, map[string]bool{"mira": true, "noah": false}, spent())
	fails = errors.New("the store is gone")
	assert.Equal(t, map[string]bool{"mira": false, "noah": false}, spent(), "the bots are listed all the same")
}

// The list carries the Bot of a further chat by that chat, and leaves
// out one whose chat the hub does not know.
func TestBots_CarriesTheBotsOfFurtherChatsByChat(t *testing.T) {
	serveFolderDaemon(t, false, "")
	client := place.New(nil)
	settings := place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}
	_, err := client.CreateBot(t.Context(), "mira", settings)
	require.NoError(t, err)
	require.NoError(t, client.DeclareChat(t.Context(), "chat-1", "mira"))
	require.NoError(t, client.DeclareChat(t.Context(), "chat-2", "mira"))
	service := app.NewPlaceService(client, nil, nil, nil, app.WithSideChats(
		func(_ context.Context, side string) (string, bool, error) {
			return "c1", side == "chat-1", nil
		}))

	got, err := service.Bots(t.Context())
	require.NoError(t, err)

	require.Len(t, got.ChatBots, 1)
	assert.Equal(t, "mira", got.ChatBots["c1"].Of)
	assert.Equal(t, "chat-1", got.ChatBots["c1"].State.Name)
	require.Len(t, got.Bots, 1)
	assert.Equal(t, "mira", got.Bots[0].Name)
}
