package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	return screenDaemonThrough(t, func(h http.Handler) http.Handler { return h })
}

// screenDaemonThrough is screenDaemon with the daemon's handler wrapped.
func screenDaemonThrough(t *testing.T, wrap func(http.Handler) http.Handler) *place.Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	server := &http.Server{Handler: wrap(daemon.Handler()), ConnContext: v1alpha1.ConnContext}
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

// botOperating answers a Bot's target list as the daemon does while the
// Bot's call runs on it: running, though the owner does not hold it.
// The reference daemon has no Bot whose call runs.
func botOperating(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/screen") {
			next.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, r)
		var list v1alpha1.ScreenTargets
		if json.Unmarshal(rec.Body.Bytes(), &list) != nil || rec.Code != http.StatusOK {
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		for i := range list.Targets {
			if !list.Targets[i].Held {
				list.Targets[i].State = v1alpha1.ScreenRunning
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	})
}

func TestScreen_ActivityNamesWhatABotOperatesTheOwnerHoldsAndAWatchLooksAt(t *testing.T) {
	client := screenDaemon(t)
	service := app.NewScreenService(client, func(string, any) {})

	idle, err := service.Activity(t.Context())
	require.NoError(t, err)
	assert.Empty(t, idle, "an idle target is no activity")

	require.NoError(t, service.Watch(t.Context(), "mira", "browser", "w1"))
	t.Cleanup(func() { service.Unwatch("w1") })
	watched, err := service.Activity(t.Context())
	require.NoError(t, err)
	require.Len(t, watched, 1)
	assert.True(t, watched[0].Watched)
	assert.False(t, watched[0].Held)

	service.Unwatch("w1")
	require.NoError(t, service.TakeOver(t.Context(), "mira", "browser"))
	held, err := service.Activity(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.True(t, held[0].Held)
	assert.False(t, held[0].Watched)
}

func TestScreen_StopAllTakesOverWhatABotOperatesAndLeavesWhatTheOwnerHolds(t *testing.T) {
	client := screenDaemonThrough(t, botOperating)
	service := app.NewScreenService(client, func(string, any) {})
	before, err := service.Activity(t.Context())
	require.NoError(t, err)
	require.Len(t, before, 1)
	require.True(t, before[0].Running, "control: the bot operates the target")
	require.False(t, before[0].Held)

	require.NoError(t, service.StopAll(t.Context()))

	targets, err := service.ScreenTargets(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, targets, 1)
	assert.True(t, targets[0].Held, "the stop took the target over")
	require.NoError(t, service.StopAll(t.Context()), "a target held already is left as it is")
}
