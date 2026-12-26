package place_test

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// screenBot serves the reference daemon with this account as the place's owner, and a Bot that declares
// an enabled browser target.
func screenBot(t *testing.T) *place.Client {
	t.Helper()
	serveMemory(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{
		Kind: declared.ScreenBrowser, Enabled: true, Hosts: []declared.EgressPermission{{Host: "news.example"}},
	})
	return client
}

func TestScreen_TakeOverAndHandBackRoundTripAndInputIsTakenWhileHeldAlone(t *testing.T) {
	client := screenBot(t)

	targets, err := client.ScreenTargets(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, targets, 1)
	assert.Equal(t, "browser", targets[0].Target)
	assert.False(t, targets[0].Held)

	input := v1alpha1.ScreenInput{Type: v1alpha1.ScreenClick, X: 1, Y: 2}
	require.ErrorIs(t, client.ScreenInput(t.Context(), "mira", "browser", input), place.ErrScreenNotHeld, "no input while the Bot has it")
	require.ErrorIs(t, client.HandBack(t.Context(), "mira", "browser"), place.ErrScreenNotHeld)

	require.NoError(t, client.TakeOver(t.Context(), "mira", "browser"))
	require.ErrorIs(t, client.TakeOver(t.Context(), "mira", "browser"), place.ErrScreenHeld)
	targets, err = client.ScreenTargets(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, targets[0].Held)
	require.NoError(t, client.ScreenInput(t.Context(), "mira", "browser", input))
	require.ErrorIs(t, client.ScreenInput(t.Context(), "mira", "browser", v1alpha1.ScreenInput{Type: "drag"}), place.ErrInvalid)

	require.NoError(t, client.HandBack(t.Context(), "mira", "browser"))
	targets, err = client.ScreenTargets(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, targets[0].Held)
}

func TestScreen_ATargetTheBotDoesNotDeclareIsNotFound(t *testing.T) {
	client := screenBot(t)

	require.ErrorIs(t, client.TakeOver(t.Context(), "mira", "phone"), place.ErrNotFound)
	_, err := client.ScreenTargets(t.Context(), "nobody")
	require.ErrorIs(t, err, place.ErrNotFound)
}

func TestScreen_WatchCallsFrameWithEachFramePNGUntilTheContextEnds(t *testing.T) {
	client := screenBot(t)
	require.NoError(t, client.TakeOver(t.Context(), "mira", "browser"))

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var (
		mu     sync.Mutex
		frames [][]byte
	)
	done := make(chan error, 1)
	go func() {
		done <- client.WatchScreen(ctx, "mira", "browser", func(png []byte) {
			mu.Lock()
			frames = append(frames, png)
			mu.Unlock()
		})
	}()
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(frames) >= 2
	}, 10*time.Second, 10*time.Millisecond)
	cancel()
	require.NoError(t, <-done, "leaving the stream is not a failure")
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, "\x89PNG", string(frames[0][:4]))
}

func TestScreen_ClearProfileIsRefusedWhileTheBotHoldsATask(t *testing.T) {
	daemon := serveMemory(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{Kind: declared.ScreenBrowser, Enabled: true})

	require.NoError(t, client.ClearProfile(t.Context(), "mira", "browser"), "a Bot with no task")
	require.NoError(t, daemon.StartTask("mira", "Browses"))
	require.ErrorIs(t, client.ClearProfile(t.Context(), "mira", "browser"), place.ErrScreenBusy)
}

func TestScreen_WatchEndsAtAnEventOverTheFrameBound(t *testing.T) {
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	inner := daemon.Handler()
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/frames") {
			inner.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		// A well-formed frame of 9 MiB: it is the size that is refused.
		_, _ = w.Write([]byte(`data: {"png":"` + strings.Repeat("A", 9<<20) + "\"}\n\n"))
	}))
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	withScreenTargets(t, client, "mira", declared.ScreenTarget{
		Kind: declared.ScreenBrowser, Enabled: true, Hosts: []declared.EgressPermission{{Host: "news.example"}},
	})

	called := false
	err = client.WatchScreen(t.Context(), "mira", "browser", func([]byte) { called = true })

	require.Error(t, err, "a line over the bound is no frame")
	assert.False(t, called)
}
