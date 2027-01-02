package place_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveWatched is serve with watch called of each request before the
// daemon takes it.
func serveWatched(t *testing.T, watch func(*http.Request)) {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}}).Handler()
	server := &http.Server{ConnContext: v1alpha1.ConnContext, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		watch(r)
		daemon.ServeHTTP(w, r)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

func TestCancelChange_TakenBetweenTheWaitsDropsTheChange(t *testing.T) {
	stop := func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/stop") }
	for name, at := range map[string]func(r *http.Request, stopped bool) bool{
		"while its chats are read": func(r *http.Request, _ bool) bool {
			return r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/"+v1alpha1.KindBot)
		},
		"while it is being stopped": func(r *http.Request, _ bool) bool { return stop(r) },
		"once it has stopped": func(r *http.Request, stopped bool) bool {
			return stopped && r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/mira")
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := place.New(nil)
			var armed, stopped atomic.Bool
			var answered atomic.Value
			serveWatched(t, func(r *http.Request) {
				if armed.Load() && at(r, stopped.Load()) && armed.CompareAndSwap(true, false) {
					// The cancel is taken at once, and the caller goes on
					// rather than wait for the change this request is of.
					gone, cancel := context.WithCancel(context.Background())
					cancel()
					answered.Store(client.CancelChange(gone, "mira"))
				}
				if stop(r) {
					stopped.Store(true)
				}
			})
			_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
			require.NoError(t, err)
			armed.Store(true)

			err = client.UpdateBot(t.Context(), "mira", settings("Engineer"))

			require.ErrorIs(t, err, place.ErrChangeCancelled)
			taken, _ := answered.Load().(error)
			require.ErrorIs(t, taken, context.Canceled, "the cancel found a change waiting")
			if name == "while its chats are read" {
				assert.False(t, stopped.Load(), "nothing is asked to stop after the cancel")
			}
			assert.Equal(t, "Game Lead", rawBot(t, "mira").Spec.Persona.Role)
			after, err := client.Describe(t.Context(), "mira")
			require.NoError(t, err)
			assert.False(t, after.Stopped)
			assert.False(t, after.Stopping)
		})
	}
}
