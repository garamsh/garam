package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// TestRunDaemon_FillsInThePersonsOwnServiceBeforeItServes holds that runDaemon applies personsOwn: a
// PC's daemon started with no login flag names its own account the login's owner, which its socket
// answers by serving the logins to it and to no one else.
func TestRunDaemon_FillsInThePersonsOwnServiceBeforeItServes(t *testing.T) {
	root, err := os.MkdirTemp("", "run")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	t.Setenv("HOME", filepath.Join(root, "home"))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "home", ".claude"), 0o700))

	cfg := aPersonsOwnService()
	cfg.apiSocket = filepath.Join(root, "api", "d.sock")
	cfg.hostDir = filepath.Join(root, "host")
	cfg.sandbox.off = true
	cfg.options.StateDir = filepath.Join(root, "state")
	cfg.options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- runDaemon(ctx, cfg) }()
	t.Cleanup(func() {
		cancel()
		<-ended
	})
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", cfg.apiSocket)
	}}}

	var status int
	require.Eventually(t, func() bool {
		response, err := client.Get("http://daemon" + v1alpha1.Prefix + "/logins")
		if err != nil {
			return false
		}
		defer response.Body.Close()
		status = response.StatusCode
		return true
	}, 10*time.Second, 10*time.Millisecond, "the daemon serves")
	assert.Equal(t, http.StatusOK, status, "the daemon's own account is the logins' owner")
}
