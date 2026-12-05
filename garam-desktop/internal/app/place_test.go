package app_test

import (
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"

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

	answer, err := app.NewPlaceService(place.New(nil)).Stop(t.Context(), "mira", place.StopAfterCurrent)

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
	got, err := app.NewPlaceService(place.New(nil)).Bots(t.Context())
	require.NoError(t, err)
	return got
}

func TestBots_AnswersADaemonThatIsNotThereAsDown(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))

	got := listing(t)

	assert.Equal(t, app.ListingDown, got.State)
	assert.NotEmpty(t, got.Detail)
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
