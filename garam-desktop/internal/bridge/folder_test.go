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

// offers has b offer the Linux's ends in f until it ends, and waits until
// they are there.
func offers(t *testing.T, b *bridge.Bridge, f bridge.Folder) (over <-chan error) {
	t.Helper()
	ended, done := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(done)
		ended <- b.Offer(context.Background(), f)
	}()
	t.Cleanup(func() {
		_ = b.Close()
		<-done
	})
	for _, socket := range []string{f.Daemon(), f.Egress(), filepath.Join(string(f), bridge.Lists)} {
		require.Eventually(t, func() bool { _, err := os.Stat(socket); return err == nil }, 5*time.Second, 10*time.Millisecond)
	}
	return ended
}

// An app that finds the holder's folder reaches the Linux's ends by it,
// and no one else's program does.
func TestOffer_GivesTheAppTheLinuxsEnds(t *testing.T) {
	f := folder(t)
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, f.Targets(), map[string]bridge.Target{bridge.Daemon: bridge.Socket(upper(t)), bridge.Egress: bridge.Socket(upper(t))})
	over := offers(t, b, f)
	assert.Equal(t, "ONE", asks(t, f.Daemon(), "one"))
	assert.Equal(t, "TWO", asks(t, f.Egress(), "two"))
	assert.Len(t, names(t, string(f)), 3, "nothing is left beside them")
	for _, name := range names(t, string(f)) {
		info, err := os.Stat(filepath.Join(string(f), name))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), name)
	}
	require.NoError(t, b.Close())
	require.NoError(t, take(t, over, "the end of what is offered"))
	_, err := net.Dial("unix", f.Daemon())
	require.Error(t, err)
	require.Error(t, f.Put(t.Context(), "models-listed", nil))
}

func TestOffer_AnswersNoOtherPersonsProgram(t *testing.T) {
	t.Cleanup(bridge.SetPeerUID(os.Geteuid() + 1))
	f := folder(t)
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Daemon: bridge.Socket(upper(t))})
	offers(t, b, f)
	c, err := net.Dial("unix", f.Daemon())
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	require.NoError(t, c.SetDeadline(time.Now().Add(5*time.Second)))
	_, _ = io.WriteString(c, "one\n")
	said, err := io.ReadAll(c)
	require.NotErrorIs(t, err, os.ErrDeadlineExceeded)
	assert.Empty(t, said)
}

func TestOffer_IsInAFolderOfThePersonsAlone(t *testing.T) {
	f := folder(t)
	require.NoError(t, os.Chmod(string(f), 0o755)) //nolint:gosec // what is refused
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, nil)
	require.ErrorContains(t, b.Offer(t.Context(), f), "open to other accounts")
	assert.Empty(t, names(t, string(f)))

	// Nor is a socket there taken for the app's or the holder's.
	require.NoError(t, os.Symlink(upper(t), f.TokenBroker()))
	require.NoError(t, os.Symlink(upper(t), filepath.Join(string(f), bridge.Lists)))
	require.ErrorContains(t, f.Put(t.Context(), "models-listed", nil), "open to other accounts")
	near, far := net.Pipe()
	defer func() { _, _ = near.Close(), far.Close() }()
	require.ErrorContains(t, f.Targets()[bridge.TokenBroker](t.Context(), near), "open to other accounts")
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

// A bridge that ends does not wait for an app that is not there.
func TestTargets_EndWithTheStream(t *testing.T) {
	f := folder(t)
	pc, linux := pipes(t)
	b, fromLinux := join(t, pc, linux, f.Targets(), nil)
	c, err := fromLinux.Dial(t.Context(), bridge.TokenBroker)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	closed := make(chan error, 1)
	go func() { closed <- b.Close() }()
	require.NoError(t, take(t, closed, "the end of the bridge"))
}
