//go:build linux

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mdlayher/vsock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// says serves a Unix socket that answers word to each connection.
func says(t *testing.T, path, word string) string {
	t.Helper()
	l, err := net.Listen("unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(c, word)
			_ = c.Close()
		}
	}()
	return path
}

func read(t *testing.T, c net.Conn, err error) string {
	t.Helper()
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	require.NoError(t, c.SetDeadline(time.Now().Add(20*time.Second)))
	b, err := io.ReadAll(c)
	require.NoError(t, err)
	return string(b)
}

type stream struct {
	io.Reader
	io.WriteCloser
}

// TestBridge_OverAProgramsStandardInputAndOutput runs the program that is
// built, as `wsl.exe` runs it, and joins it as the app does.
func TestBridge_OverAProgramsStandardInputAndOutput(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "garam-linux-bridge")
	out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput() //nolint:gosec // this package
	require.NoError(t, err, string(out))
	at := func(name string) string { return filepath.Join(dir, name) }
	require.NoError(t, os.Mkdir(at("lists"), 0o700))
	require.NoError(t, os.WriteFile(at("broker"), nil, 0o600), "one that an earlier bridge left")
	cmd := exec.Command(program, "--daemon", says(t, at("daemon"), "the daemon"), "--egress", says(t, at("egress"), "the gateway"), //nolint:gosec // built above
		"--token-broker", at("broker"), "--lists", at("lists"), "--told", dir)
	cmd.Stderr = t.Output()
	in, err := cmd.StdinPipe()
	require.NoError(t, err)
	from, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	b, err := bridge.Join(t.Context(), stream{from, in}, bridge.PC, map[string]bridge.Target{
		bridge.TokenBroker: bridge.Socket(says(t, at("app"), "the app")),
	}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	c, err := b.Dial(t.Context(), bridge.Daemon)
	assert.Equal(t, "the daemon", read(t, c, err))
	c, err = b.Dial(t.Context(), bridge.Egress)
	assert.Equal(t, "the gateway", read(t, c, err))
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, []byte("{}")))
	require.FileExists(t, at(bridge.PCAddresses))
	info, err := os.Stat(at("broker"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	c, err = net.Dial("unix", at("broker"))
	assert.Equal(t, "the app", read(t, c, err))

	require.NoError(t, b.Close())
	require.NoError(t, cmd.Wait(), "it ends with its stream")
}

// peers is a listener whose streams come from the context ids it is given.
type peers struct {
	next chan net.Conn
	over chan struct{}
}

func (p peers) Accept() (net.Conn, error) {
	select {
	case c := <-p.next:
		return c, nil
	case <-p.over:
		return nil, errors.New("closed")
	}
}
func (p peers) Close() error { close(p.over); return nil }
func (peers) Addr() net.Addr { return &vsock.Addr{} }

type peer struct {
	net.Conn
	id uint32
}

func (p peer) RemoteAddr() net.Addr { return &vsock.Addr{ContextID: p.id} }

func TestFromPC_TakesTheStreamOfThePCAloneAndTheLatest(t *testing.T) {
	l := peers{next: make(chan net.Conn), over: make(chan struct{})}
	served, ended := make(chan uint32, 8), make(chan struct{}, 8)
	ctx, cancel := context.WithCancel(t.Context())
	over := make(chan error, 1)
	go func() {
		over <- fromPC(ctx, l, func(ctx context.Context, c net.Conn) {
			served <- c.RemoteAddr().(*vsock.Addr).ContextID
			<-ctx.Done()
			ended <- struct{}{}
		}, slog.New(slog.DiscardHandler))
	}()
	for _, id := range []uint32{0, vsock.Local, 3, 4294967295} {
		here, there := net.Pipe()
		l.next <- peer{there, id}
		_, err := here.Read(make([]byte, 1))
		require.ErrorIs(t, err, io.EOF, "a stream from %d is closed", id)
	}
	assert.Empty(t, served)
	_, first := net.Pipe()
	l.next <- peer{first, vsock.Host}
	assert.Equal(t, uint32(vsock.Host), <-served)
	assert.Empty(t, ended)
	_, second := net.Pipe()
	l.next <- peer{second, vsock.Host}
	<-ended
	assert.Equal(t, uint32(vsock.Host), <-served, "the holder's next stream")
	cancel()
	<-ended
	require.Error(t, <-over)
}
