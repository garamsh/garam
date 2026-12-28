package bridge_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

var quiet = slog.New(slog.DiscardHandler)

// twoPipes is a stream over a pipe each way, as the standard input and
// output of a program are.
type twoPipes struct {
	io.ReadCloser
	to io.WriteCloser
}

func (p twoPipes) Write(b []byte) (int, error) { return p.to.Write(b) }
func (p twoPipes) Close() error                { return errors.Join(p.ReadCloser.Close(), p.to.Close()) }

func pipes(t *testing.T) (pc, linux io.ReadWriteCloser) {
	t.Helper()
	in, toLinux, err := os.Pipe()
	require.NoError(t, err)
	fromLinux, out, err := os.Pipe()
	require.NoError(t, err)
	return twoPipes{fromLinux, toLinux}, twoPipes{in, out}
}

func sockets(t *testing.T) (pc, linux io.ReadWriteCloser) {
	t.Helper()
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "s"))
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	pc, err = net.Dial("unix", l.Addr().String())
	require.NoError(t, err)
	linux, err = l.Accept()
	require.NoError(t, err)
	return pc, linux
}

// join joins the two ends of a stream, each side with its targets.
func join(t *testing.T, pc, linux io.ReadWriteCloser, onPC, onLinux map[string]bridge.Target) (fromPC, fromLinux *bridge.Bridge) {
	t.Helper()
	type side struct {
		b   *bridge.Bridge
		err error
	}
	other := make(chan side, 1)
	go func() {
		b, err := bridge.Join(context.Background(), linux, bridge.Linux, onLinux, quiet)
		other <- side{b, err}
	}()
	fromPC, err := bridge.Join(t.Context(), pc, bridge.PC, onPC, quiet)
	require.NoError(t, err)
	there := <-other
	require.NoError(t, there.err)
	t.Cleanup(func() { _, _ = fromPC.Close(), there.b.Close() })
	return fromPC, there.b
}

// upper serves a Unix socket that answers the line it was sent in
// capitals and ends.
func upper(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				said, _ := bufio.NewReader(c).ReadString('\n')
				_, _ = c.Write([]byte(strings.ToUpper(strings.TrimSuffix(said, "\n"))))
				_ = c.Close()
			}()
		}
	}()
	return path
}

func ask(t *testing.T, b *bridge.Bridge, name, said string) string {
	t.Helper()
	c, err := b.Dial(t.Context(), name)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	require.NoError(t, c.SetDeadline(time.Now().Add(20*time.Second)))
	_, err = io.WriteString(c, said+"\n")
	require.NoError(t, err)
	answer, err := io.ReadAll(c)
	require.NoError(t, err)
	return string(answer)
}

func TestBridge_JoinsNamedSocketsBothWays(t *testing.T) {
	for name, stream := range map[string]func(*testing.T) (io.ReadWriteCloser, io.ReadWriteCloser){"pipes": pipes, "a socket": sockets} {
		t.Run(name, func(t *testing.T) {
			pc, linux := stream(t)
			fromPC, fromLinux := join(t, pc, linux,
				map[string]bridge.Target{bridge.TokenBroker: bridge.Socket(upper(t))},
				map[string]bridge.Target{bridge.Daemon: bridge.Socket(upper(t))})
			assert.Equal(t, "FROM THE PC", ask(t, fromPC, bridge.Daemon, "from the pc"))
			assert.Equal(t, "FROM THE LINUX", ask(t, fromLinux, bridge.TokenBroker, "from the linux"))
			big := strings.Repeat("a", 3<<20)
			assert.Equal(t, strings.ToUpper(big), ask(t, fromPC, bridge.Daemon, big))
		})
	}
}

func TestBridge_JoinsNoOtherName(t *testing.T) {
	pc, linux := sockets(t)
	socket := upper(t)
	fromPC, fromLinux := join(t, pc, linux,
		map[string]bridge.Target{bridge.TokenBroker: bridge.Socket(socket)},
		map[string]bridge.Target{bridge.Daemon: bridge.Socket(socket)})
	for _, name := range []string{"", "egress", bridge.TokenBroker, "/run/x", "unix:/run/x", "127.0.0.1:22", "daemon ", "../daemon"} {
		_, err := fromPC.Dial(t.Context(), name)
		require.ErrorIs(t, err, bridge.ErrRefused, name)
	}
	for _, name := range []string{socket + strings.Repeat("d", 100), bridge.Daemon + strings.Repeat("\x00", 1000)} {
		_, err := fromPC.Dial(t.Context(), name)
		require.Error(t, err)
	}
	_, err := fromLinux.Dial(t.Context(), bridge.Daemon)
	require.ErrorIs(t, err, bridge.ErrRefused, "the Linux opens the token broker alone")
	assert.Equal(t, "STILL HERE", ask(t, fromPC, bridge.Daemon, "still here"))
}

func TestJoin_RefusesAnotherVersion(t *testing.T) {
	pc, linux := sockets(t)
	go func() { _, _ = io.WriteString(linux, "garam-bridge 2\n") }()
	_, err := bridge.Join(t.Context(), pc, bridge.PC, nil, quiet)
	require.ErrorIs(t, err, bridge.ErrVersion)
	_, err = io.ReadAll(linux)
	require.NoError(t, err, "the stream is closed")
}

// A program that failed to start the bridge is not one of another version,
// and what it says is kept.
func TestJoin_KeepsWhatASideThatIsNoBridgeSays(t *testing.T) {
	for _, said := range []string{"no", "There is no distribution with the supplied name.\n"} {
		pc, linux := sockets(t)
		go func() { _, _ = io.WriteString(linux, said); _ = linux.Close() }()
		_, err := bridge.Join(t.Context(), pc, bridge.PC, nil, quiet)
		require.ErrorIs(t, err, bridge.ErrNoBridge)
		require.NotErrorIs(t, err, bridge.ErrVersion)
		assert.ErrorContains(t, err, strings.TrimSuffix(said, "\n"))
	}
}

func TestJoin_WaitsForNoSilentSide(t *testing.T) {
	pc, _ := sockets(t)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := bridge.Join(ctx, pc, bridge.PC, nil, quiet)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestBridge_EndsEveryConnectionWithItsStream(t *testing.T) {
	pc, linux := pipes(t)
	over := make(chan struct{})
	fromPC, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Daemon: func(_ context.Context, c net.Conn) error {
		defer close(over)
		_, err := io.Copy(io.Discard, c)
		return err
	}})
	c, err := fromPC.Dial(t.Context(), bridge.Daemon)
	require.NoError(t, err)
	_ = linux.Close() // the bridge there may be first
	<-fromPC.Done()
	_, err = c.Read(make([]byte, 1))
	require.Error(t, err)
	<-over
	_, err = fromPC.Dial(t.Context(), bridge.Daemon)
	require.Error(t, err)
}

// One that is not read holds no other up, and takes no more than its
// window of the memory.
func TestBridge_GoesOnBesideAConnectionThatIsNotRead(t *testing.T) {
	pc, linux := pipes(t)
	stuck := make(chan struct{})
	fromPC, _ := join(t, pc, linux, nil, map[string]bridge.Target{
		"stuck":       func(context.Context, net.Conn) error { <-stuck; return nil },
		bridge.Daemon: bridge.Socket(upper(t)),
	})
	defer close(stuck)
	c, err := fromPC.Dial(t.Context(), "stuck")
	require.NoError(t, err)
	require.NoError(t, c.SetWriteDeadline(time.Now().Add(500*time.Millisecond)))
	sent, err := io.Copy(c, io.LimitReader(zeros{}, 64<<20))
	require.Error(t, err, "it waits for its reader")
	assert.LessOrEqual(t, sent, int64(1<<20))
	assert.Equal(t, "QUICK", ask(t, fromPC, bridge.Daemon, "quick"))
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }

func TestDial_EndsWithItsContext(t *testing.T) {
	pc, linux := sockets(t)
	go func() { _, _ = io.WriteString(linux, "garam-bridge 1\n"); _, _ = io.Copy(io.Discard, linux) }()
	b, err := bridge.Join(t.Context(), pc, bridge.PC, nil, quiet)
	require.NoError(t, err)
	defer func() { _ = b.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	began := time.Now()
	_, err = b.Dial(ctx, bridge.Daemon)
	require.Error(t, err)
	assert.Less(t, time.Since(began), 5*time.Second)
}
