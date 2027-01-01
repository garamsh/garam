//go:build linux

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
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
	l := newLinux(t)
	at := l.at
	require.NoError(t, os.WriteFile(at("broker"), nil, 0o600), "one that an earlier bridge left")
	b, cmd := l.bridge(t, "the app")

	c, err := b.Dial(t.Context(), bridge.Daemon)
	assert.Equal(t, "the daemon", read(t, c, err))
	c, err = b.Dial(t.Context(), bridge.Egress)
	assert.Equal(t, "the gateway", read(t, c, err))
	telling, stop := context.WithCancel(t.Context())
	told := make(chan struct{})
	go func() {
		defer close(told)
		b.Tell(telling, bridge.Told{
			Addresses: func(context.Context) ([]netip.Prefix, error) {
				return []netip.Prefix{netip.MustParsePrefix("192.0.2.7/24")}, nil
			},
			Memory: func(context.Context) (bridge.Memory, error) {
				return bridge.Memory{Total: 8 << 30, Available: 1 << 30}, nil
			},
		})
	}()
	for _, name := range []string{bridge.PCAddresses, bridge.PCMemory} {
		require.Eventually(t, func() bool { _, err := os.Stat(at(name)); return err == nil }, 20*time.Second, 10*time.Millisecond, name)
	}
	stop()
	<-told
	l.answers(t, "the app")
	info, err := os.Stat(at("broker"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	require.NoError(t, b.Close())
	require.NoError(t, cmd.Wait(), "it ends with its stream")
}

// linux is what the program finds in garam's Linux: its sockets and folders.
type linux struct{ dir, program string }

// newFolder is a folder for sockets: a test's own has a name too long for
// a socket's path.
func newFolder(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "b")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func newLinux(t *testing.T) linux {
	t.Helper()
	l := linux{dir: newFolder(t)}
	l.program = l.at("garam-linux-bridge")
	out, err := exec.Command("go", "build", "-o", l.program, ".").CombinedOutput() //nolint:gosec // this package
	require.NoError(t, err, string(out))
	require.NoError(t, os.Mkdir(l.at("lists"), 0o700))
	says(t, l.at("daemon"), "the daemon")
	says(t, l.at("egress"), "the gateway")
	return l
}

func (l linux) at(name string) string { return filepath.Join(l.dir, name) }

func (l linux) command(more ...string) *exec.Cmd {
	return exec.Command(l.program, append([]string{"--daemon", l.at("daemon"), "--egress", l.at("egress"), //nolint:gosec // built above
		"--token-broker", l.at("broker"), "--lists", l.at("lists"), "--told", l.dir}, more...)...)
}

// bridge runs the program and joins it as an app whose token broker says word.
func (l linux) bridge(t *testing.T, word string) (*bridge.Bridge, *exec.Cmd) {
	t.Helper()
	cmd := l.command()
	cmd.Stderr = t.Output()
	in, err := cmd.StdinPipe()
	require.NoError(t, err)
	from, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	b, err := bridge.Join(t.Context(), stream{from, in}, bridge.PC, map[string]bridge.Target{
		bridge.TokenBroker: bridge.Socket(says(t, l.at(strings.ReplaceAll(word, " ", "-")), word)),
	}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	return b, cmd
}

// ask is what the token broker answers a program of the Linux.
func (l linux) ask() (string, error) {
	c, err := net.Dial("unix", l.at("broker"))
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	if err := c.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return "", err
	}
	b, err := io.ReadAll(c)
	return string(b), err
}

// answers waits until the token broker of the app that says word answers.
func (l linux) answers(t *testing.T, word string) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		got, err := l.ask()
		assert.NoError(c, err)
		assert.Equal(c, word, got)
	}, 20*time.Second, 10*time.Millisecond)
}

// The app that follows another may join its bridge before the one of
// before has ended, whose end leaves the socket of the later alone.
func TestBridge_OneThatEndsLeavesTheSocketOfALaterOne(t *testing.T) {
	l := newLinux(t)
	first, firstCmd := l.bridge(t, "the first app")
	l.answers(t, "the first app")
	second, _ := l.bridge(t, "the second app")
	defer func() { _ = second.Close() }()
	l.answers(t, "the second app")
	require.NoError(t, first.Close())
	require.NoError(t, firstCmd.Wait())
	got, err := l.ask()
	require.NoError(t, err)
	assert.Equal(t, "the second app", got)
}

// A program of the Linux that asks while a later bridge takes the place of
// one before is answered by either, and never finds no socket.
func TestListen_LeavesNoTimeWithoutASocket(t *testing.T) {
	dir := newFolder(t)
	path := filepath.Join(dir, "broker")
	place := func() {
		l, err := bridge.Listen(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = l.Close() })
		go func() {
			for c, err := l.Accept(); err == nil; c, err = l.Accept() {
				_ = c.Close()
			}
		}()
	}
	place()
	over, asked := make(chan struct{}), make(chan error, 1)
	go func() {
		for {
			c, err := net.Dial("unix", path)
			if err != nil {
				asked <- err
				return
			}
			_ = c.Close()
			select {
			case <-over:
				asked <- nil
				return
			default:
			}
		}
	}()
	for range 300 {
		place()
	}
	close(over)
	require.NoError(t, <-asked)
	left, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, left, 1, "the socket alone")
}

// A PC that says nothing more does not hold the program that is told to end.
func TestBridge_EndsWhenItIsToldToThoughThePCIsSilent(t *testing.T) {
	l := newLinux(t)
	cmd := l.command()
	in, err := cmd.StdinPipe()
	require.NoError(t, err)
	from, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	defer func() { _ = cmd.Process.Kill() }()
	greeting := "garam-bridge 1\n"
	_, err = io.WriteString(in, greeting)
	require.NoError(t, err)
	_, err = io.ReadFull(from, make([]byte, len(greeting)))
	require.NoError(t, err)
	require.Eventually(t, func() bool { _, err := os.Stat(l.at("broker")); return err == nil }, 20*time.Second, 10*time.Millisecond)

	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
	over := make(chan error, 1)
	go func() { over <- cmd.Wait() }()
	select {
	case err := <-over:
		assert.NoError(t, err)
	case <-time.After(5 * endWait):
		t.Fatal("it waits for the PC")
	}
}

func TestBridge_StartsOnlyWithASocketHandedOverAndAFolderOfItsOwn(t *testing.T) {
	l := newLinux(t)
	out, err := l.command("--vsock").CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(out), "hands over no socket")

	require.NoError(t, os.Chmod(l.dir, 0o755)) //nolint:gosec // what is refused
	_, err = bridge.Listen(t.Context(), l.at("broker"))
	require.ErrorContains(t, err, "open to other accounts")
	for what, folder := range map[string]string{"what the PC tells": l.dir, "the gateway's lists": l.at("lists")} {
		require.NoError(t, os.Chmod(folder, 0o770)) //nolint:gosec // what is refused
		out, err = l.command().CombinedOutput()
		require.Error(t, err)
		assert.Contains(t, string(out), "the folder of "+what)
		assert.Contains(t, string(out), "open to other accounts")
		require.NoError(t, os.Chmod(folder, 0o755)) //nolint:gosec // no other writes it
	}
	out, err = l.command("--lists", l.at("none")).CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(out), "no such file")
	command := l.command()
	command.Stdin = strings.NewReader("")
	out, err = command.CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(out), "greet the other side", "the control: both folders are taken")
	require.NoError(t, os.Chmod(l.dir, 0o700)) //nolint:gosec // the control
	broker, err := bridge.Listen(t.Context(), l.at("broker"))
	require.NoError(t, err)
	require.NoError(t, broker.Close())
}

// A port that every program of the Linux can listen at is none of the bridge's.
func TestAtPort_TakesTheBridgesAlone(t *testing.T) {
	assert.Less(t, bridge.Port, 1024)
	require.NoError(t, atPort(&vsock.Addr{ContextID: 3, Port: bridge.Port}))
	require.Error(t, atPort(&vsock.Addr{ContextID: 3, Port: 5000}))
	require.Error(t, atPort(&net.UnixAddr{Name: "/run/x"}))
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

// The app's connections to the gateway hold the lease, so the bridge ends
// nothing while one is there.
func TestServe_TheAppsConnectionsToTheGatewayHoldTheLease(t *testing.T) {
	dir := newFolder(t)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "lists"), 0o700))
	// A gateway that keeps a connection open, as one between two requests.
	gateway, err := net.Listen("unix", filepath.Join(dir, "egress"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = gateway.Close() })
	var ends atomic.Int32
	const leased = 300 * time.Millisecond
	c := config{
		egress: filepath.Join(dir, "egress"), daemon: filepath.Join(dir, "daemon"),
		broker: filepath.Join(dir, "broker"), lists: filepath.Join(dir, "lists"), told: dir,
		held: bridge.NewLease(t.Context(), leased, func(context.Context) error { ends.Add(1); return nil }, slog.New(slog.DiscardHandler)),
	}
	pc, there := net.Pipe()
	served := make(chan struct{})
	go func() {
		defer close(served)
		assert.NoError(t, serve(t.Context(), there, c, slog.New(slog.DiscardHandler)))
	}()
	b, err := bridge.Join(t.Context(), pc, bridge.PC, nil, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close(); <-served })

	conn, err := b.Dial(t.Context(), bridge.Egress)
	require.NoError(t, err)
	kept, err := gateway.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = kept.Close() })
	time.Sleep(3 * leased)
	require.Zero(t, ends.Load(), "ended with the app connected")

	require.NoError(t, conn.Close())
	require.Eventually(t, func() bool { return ends.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
}

// The bridge is of the image of garam's programs and the gateway's unit of
// the system: the name it ends is one the system has.
func TestTheSystemHasTheUnitOfTheGatewayThatTheBridgeEnds(t *testing.T) {
	assert.FileExists(t, "../../../packaging/linux-system/files/macos/usr/lib/systemd/user/"+gatewayUnit)
}
