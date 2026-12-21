package app_test

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// screenDaemon serves the reference daemon and a Bot, mira, that declares an enabled browser target.
func screenDaemon(t *testing.T) *place.Client {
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

	client := place.New(nil)
	form := place.Settings{
		Definition:  place.Definition{Role: "Reviewer", Harness: "claude-code"},
		Environment: place.Environment{Files: declared.LifetimeBot, Size: place.StandardClass},
		Screen:      &place.ScreenSetting{Enabled: true, Hosts: []string{"news.example"}},
	}
	_, err = client.CreateBot(t.Context(), "mira", form)
	require.NoError(t, err)
	require.NoError(t, client.UpdateBot(t.Context(), "mira", form))
	return client
}

func TestScreen_TakeOverHandBackAndWatchRelayFramesToThePage(t *testing.T) {
	client := screenDaemon(t)
	var (
		mu     sync.Mutex
		frames []app.ScreenFrame
		ended  []app.ScreenEnd
	)
	service := app.NewScreenService(client, func(event string, data any) {
		mu.Lock()
		defer mu.Unlock()
		switch v := data.(type) {
		case app.ScreenFrame:
			frames = append(frames, v)
		case app.ScreenEnd:
			ended = append(ended, v)
		}
	})

	targets, err := service.ScreenTargets(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, targets, 1)
	assert.False(t, targets[0].Held)

	require.NoError(t, service.TakeOver(t.Context(), "mira", "browser"))
	require.NoError(t, service.Input(t.Context(), "mira", "browser", v1alpha1.ScreenInput{Type: v1alpha1.ScreenClick, X: 1, Y: 1}))
	require.NoError(t, service.Watch(t.Context(), "mira", "browser", "w1"))
	require.Error(t, service.Watch(t.Context(), "mira", "browser", "w1"), "a watch name is used once")
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(frames) >= 1
	}, 10*time.Second, 10*time.Millisecond)
	service.Unwatch("w1")
	require.NoError(t, service.HandBack(t.Context(), "mira", "browser"))

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, "w1", frames[0].Watch)
	assert.NotEmpty(t, frames[0].PNG)
	assert.Empty(t, ended, "an Unwatch is not an end")
}
