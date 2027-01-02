package daemon_test

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	workerdaemon "github.com/garamsh/garam/garam-desktop/internal/worker/daemon"
)

// A daemon that refuses to stop a message is still asked to stop the Bot.
func TestDaemon_EndStopsTheBotThoughAMessageIsNotStopped(t *testing.T) {
	// A socket's path is short, which a test's own directory is not.
	dir, err := os.MkdirTemp("", "d")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "s")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	var askedOfBot atomic.Bool
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == v1alpha1.VersionsPath:
			_ = json.NewEncoder(w).Encode(v1alpha1.Versions{Versions: []v1alpha1.ServedVersion{
				{Version: v1alpha1.Version, SpecRelease: v1alpha1.SpecRelease},
			}})
		case strings.HasSuffix(r.URL.Path, "/messages/turn-1/stop"):
			w.WriteHeader(http.StatusInternalServerError)
		default:
			askedOfBot.Store(askedOfBot.Load() || strings.HasSuffix(r.URL.Path, "/objects/Bot/side"))
			w.WriteHeader(http.StatusNotFound)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { assert.NoError(t, server.Close()) })
	t.Setenv(v1alpha1.SocketEnv, socket)

	err = workerdaemon.New(place.New(nil), "").End(t.Context(), "side", []string{"turn-1"})

	assert.Error(t, err)
	assert.True(t, askedOfBot.Load())
}
