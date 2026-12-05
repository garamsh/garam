package daemonapi_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/handover"
	"github.com/garamsh/garam/connector/internal/handover/daemonapi"
)

// serve answers a socket on which every request gets handler.
func serve(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	// A socket's path is short, which t.TempDir's is not.
	dir, err := os.MkdirTemp("", "d")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "s")
	server := httptest.NewUnstartedServer(handler)
	require.NoError(t, server.Listener.Close())
	server.Listener, err = net.Listen("unix", socket)
	require.NoError(t, err)
	server.Start()
	t.Cleanup(server.Close)
	return socket
}

func TestList_ReportsAnUnsupportedReleaseApartFromADownDaemon(t *testing.T) {
	socket := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, err := io.WriteString(w,
			`{"versions":[{"version":"v1alpha1","specRelease":"1.0.0"}]}`)
		assert.NoError(t, err)
	})

	_, err := daemonapi.New(socket).List(context.Background())
	assert.ErrorIs(t, err, handover.ErrUnsupported)

	_, err = daemonapi.New(socket + ".gone").List(context.Background())
	require.Error(t, err)
	assert.NotErrorIs(t, err, handover.ErrUnsupported)
}
