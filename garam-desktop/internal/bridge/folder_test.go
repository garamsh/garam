//go:build unix

package bridge_test

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// folder is a holder's, whose path has room for a socket.
func folder(t *testing.T) bridge.Folder {
	t.Helper()
	dir, err := os.MkdirTemp("", "f")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return bridge.Folder(dir)
}

func asks(t *testing.T, socket, word string) string {
	t.Helper()
	c, err := net.Dial("unix", socket)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	require.NoError(t, c.SetDeadline(time.Now().Add(20*time.Second)))
	_, err = io.WriteString(c, word+"\n")
	require.NoError(t, err)
	said, err := io.ReadAll(c)
	require.NoError(t, err)
	return string(said)
}

// An app that finds the holder's folder reaches the Linux's ends by it.
func TestOffer_GivesTheAppTheLinuxsEnds(t *testing.T) {
	f, told, gateway := folder(t), t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, f.Targets(), map[string]bridge.Target{
		bridge.Daemon: bridge.Socket(upper(t)), bridge.Egress: bridge.Socket(upper(t)), bridge.Lists: bridge.Files(told, gateway),
	})
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan error, 1)
	go func() { over <- b.Offer(ctx, f) }()
	hosts := egresssocket.ID("ada") + ".hosts"
	require.Eventually(t, func() bool { return f.Put(t.Context(), hosts, []byte("one")) == nil }, 5*time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool { return len(names(t, string(f))) == 3 }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, "ONE", asks(t, f.Daemon(), "one"))
	assert.Equal(t, "TWO", asks(t, f.Egress(), "two"))
	for _, name := range names(t, string(f)) {
		info, err := os.Stat(filepath.Join(string(f), name))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), name)
	}

	// Each app says its lists anew, and the last one said is there.
	require.NoError(t, f.Put(t.Context(), hosts, []byte("two")))
	got, err := os.ReadFile(filepath.Join(gateway, hosts))
	require.NoError(t, err)
	assert.Equal(t, "two", string(got))
	require.NoError(t, f.Remove(t.Context(), hosts))
	assert.Empty(t, names(t, gateway))
	for _, name := range []string{bridge.PCAddresses, bridge.PCMemory, "control"} {
		require.ErrorIs(t, f.Put(t.Context(), name, []byte(`{"networks":[]}`)), bridge.ErrRefused, name)
		require.ErrorIs(t, f.Remove(t.Context(), name), bridge.ErrRefused, name)
	}
	assert.Empty(t, names(t, told), "the holder alone tells of the PC")

	stop()
	require.NoError(t, <-over)
	_, err = net.Dial("unix", f.Daemon())
	require.Error(t, err)
	require.Error(t, f.Put(t.Context(), hosts, nil))
}

func TestOffer_IsInAFolderOfThePersonsAlone(t *testing.T) {
	f := folder(t)
	require.NoError(t, os.Chmod(string(f), 0o755)) //nolint:gosec // what is refused
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, nil)
	require.ErrorContains(t, b.Offer(t.Context(), f), "open to other accounts")
	assert.Empty(t, names(t, string(f)))
}

// The gateway's question for a token waits for an app that is replaced.
func TestTargets_HaveTheTokenBrokerAloneAndWaitForTheApp(t *testing.T) {
	f := folder(t)
	pc, linux := pipes(t)
	_, fromLinux := join(t, pc, linux, f.Targets(), nil)
	for _, name := range []string{bridge.Daemon, bridge.Egress, bridge.Lists} {
		_, err := fromLinux.Dial(t.Context(), name)
		require.ErrorIs(t, err, bridge.ErrRefused, name)
	}
	c, err := fromLinux.Dial(t.Context(), bridge.TokenBroker)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	_, err = io.WriteString(c, "a token\n")
	require.NoError(t, err)
	time.Sleep(300 * time.Millisecond)
	require.NoError(t, os.Symlink(upper(t), f.TokenBroker()))
	require.NoError(t, c.SetDeadline(time.Now().Add(20*time.Second)))
	said, err := io.ReadAll(c)
	require.NoError(t, err)
	assert.Equal(t, "A TOKEN", string(said))
}
