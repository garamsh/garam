package daemon_test

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// A daemon from before messages answers 404 for their paths, which is
// not a Bot it does not hold.
func TestGive_WaitsForADaemonOlderThanMessages(t *testing.T) {
	dir, err := os.MkdirTemp("", "msg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+v1alpha1.VersionsPath, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"versions":[{"version":"` + v1alpha1.Version + `","specRelease":"0.4.0"}]}`))
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	err = daemon.New(place.New(nil)).Give(t.Context(), "mira", "m1", "hello")

	assert.ErrorIs(t, err, message.ErrUnreachable)
	assert.NotErrorIs(t, err, message.ErrGone)
}
