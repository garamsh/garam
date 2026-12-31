//go:build unix

// These tests are of the PC's side alone. internal/bridge opens no folder
// on Windows yet.

package egress_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
)

// A holder that stands still takes a connection all the same, and a key
// that is taken back would wait behind it.
func TestInLinux_WaitsForNoHolderThatDoesNotAnswer(t *testing.T) {
	f := bridge.Folder(gatewayDir(t))
	l, err := net.Listen("unix", filepath.Join(string(f), bridge.Lists))
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	copied := gatewayDir(t)
	require.NoError(t, os.Mkdir(egresssocket.Sockets(copied), 0o700))
	require.NoError(t, egresssocket.WriteModels(copied, "ann", []egresssocket.Model{{Provider: "anthropic", Secret: "g", Placeholder: "p"}}))
	for name, call := range map[string]func(*egress.Gateway) error{
		"unlist": func(g *egress.Gateway) error { return g.UnlistModelKeys(ctx) },
		"hold":   func(g *egress.Gateway) error { return g.HoldNoModelKeys(ctx) },
		"set":    func(g *egress.Gateway) error { _, err := g.Set(ctx, nil, nil); return err },
	} {
		for _, dir := range []string{copied, gatewayDir(t)} {
			g := egress.NewInLinux(dir, f, confirmed)
			egress.Limit(g, 100*time.Millisecond)
			require.ErrorIs(t, call(g), egress.ErrUnreachable, name)
		}
	}
	assert.NoError(t, ctx.Err(), "each ended by itself")
}

// What went wrong on the way goes to the log and the screen.
func TestInLinux_NamesNoFolderOfTheOwners(t *testing.T) {
	f := bridge.Folder(filepath.Join(gatewayDir(t), "a person"))
	g := egress.NewInLinux(gatewayDir(t), f, confirmed)
	says := func(what string) {
		t.Helper()
		err := g.UnlistModelKeys(t.Context())
		require.ErrorIs(t, err, egress.ErrUnreachable)
		assert.Contains(t, err.Error(), what)
		assert.NotContains(t, err.Error(), "person")
	}
	says("no such file")
	require.NoError(t, os.Mkdir(string(f), 0o700))
	says("no such file")
	require.NoError(t, os.Chmod(string(f), 0o755)) //nolint:gosec // what is refused
	says("open to other accounts")
}
