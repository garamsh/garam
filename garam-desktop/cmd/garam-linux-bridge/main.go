// Command garam-linux-bridge is the end of the bridge (package bridge)
// in a Linux of garam's own on a PC. With --vsock it takes the stream
// from the PC over virtio-vsock, as on macOS, at a socket the service
// manager listens at and hands it. Without it the stream is its standard
// input and output, as `wsl.exe` gives them on Windows.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/mdlayher/vsock"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// endWait is how long the bridge ends by itself once it is told to. A read
// of the standard input that waits for the PC ends by nothing else.
const endWait = 3 * time.Second

type config struct {
	vsock                               bool
	daemon, egress, broker, lists, told string
}

func main() {
	var c config
	flag.BoolVar(&c.vsock, "vsock", false, "take the PC's stream at the vsock socket the service manager hands over; unset, the stream is the standard input and output")
	flag.StringVar(&c.daemon, "daemon", v1alpha1.SocketPath(), "the daemon's socket")
	flag.StringVar(&c.egress, "egress", "", "the socket of the gateway's keeper")
	flag.StringVar(&c.broker, "token-broker", "", "the socket to serve the PC's token broker on")
	flag.StringVar(&c.lists, "lists", "", "the folder of the gateway's lists")
	flag.StringVar(&c.told, "told", "", "the folder of the PC's addresses")
	flag.Parse()
	// The standard output may be the stream.
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	defer context.AfterFunc(ctx, func() {
		time.Sleep(endWait)
		os.Exit(0)
	})()
	if err := run(ctx, c, log); err != nil && ctx.Err() == nil {
		log.Error("the bridge ended", "error", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, c config, log *slog.Logger) error {
	for name, value := range map[string]string{"daemon": c.daemon, "egress": c.egress, "token-broker": c.broker, "lists": c.lists, "told": c.told} {
		if value == "" {
			return fmt.Errorf("--%s is not set", name)
		}
	}
	for what, folder := range map[string]string{"the PC's addresses": c.told, "the gateway's lists": c.lists} {
		if err := ours(folder, 0o022); err != nil {
			return fmt.Errorf("the folder of %s: %w", what, err)
		}
	}
	if !c.vsock {
		return serve(ctx, stdio{}, c, log)
	}
	l, err := handed()
	if err != nil {
		return fmt.Errorf("listen for the PC: %w", err)
	}
	return fromPC(ctx, l, func(ctx context.Context, stream net.Conn) {
		if err := serve(ctx, stream, c, log); err != nil {
			log.Warn("the PC's stream ended", "error", err)
		}
	}, log)
}

// handedFD is the first descriptor the service manager hands over
// (sd_listen_fds(3)).
const handedFD = 3

// handed is the vsock listener the service manager handed over, which
// listens at bridge.Port alone.
func handed() (net.Listener, error) {
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return nil, errors.New("the service manager hands over no socket")
	}
	f := os.NewFile(handedFD, "vsock")
	l, err := vsock.FileListener(f)
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if err := atPort(l.Addr()); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

// atPort refuses an address that is not vsock's at bridge.Port.
func atPort(addr net.Addr) error {
	if a, ok := addr.(*vsock.Addr); !ok || a.Port != bridge.Port {
		return fmt.Errorf("the socket is at %v and not at the vsock port %d", addr, bridge.Port)
	}
	return nil
}

// fromPC serves the streams that the PC opens at l, one at a time: a new
// one takes the place of the one before, whose holder is gone. A stream
// of anyone else, a program of this Linux among them, is closed.
func fromPC(ctx context.Context, l net.Listener, serve func(context.Context, net.Conn), log *slog.Logger) error {
	defer context.AfterFunc(ctx, func() { _ = l.Close() })()
	var last sync.WaitGroup
	defer last.Wait()
	end := func() {}
	defer func() { end() }()
	for {
		stream, err := l.Accept()
		if err != nil {
			return fmt.Errorf("accept the PC's stream: %w", err)
		}
		if a, ok := stream.RemoteAddr().(*vsock.Addr); !ok || a.ContextID != vsock.Host {
			log.Warn("a stream that is not the PC's was refused", "from", stream.RemoteAddr())
			_ = stream.Close()
			continue
		}
		end()
		last.Wait()
		one, cancel := context.WithCancel(ctx)
		end = cancel
		last.Go(func() { serve(one, stream) })
	}
}

// serve joins stream until it or ctx ends.
func serve(ctx context.Context, stream io.ReadWriteCloser, c config, log *slog.Logger) error {
	b, err := bridge.Join(ctx, stream, bridge.Linux, map[string]bridge.Target{
		bridge.Daemon: bridge.Socket(c.daemon),
		bridge.Egress: bridge.Socket(c.egress),
		bridge.Lists:  bridge.Files(c.told, c.lists),
	}, log)
	if err != nil {
		return err
	}
	defer func() { _ = b.Close() }()
	broker, err := listen(ctx, c.broker)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { _ = broker.Close() })()
	var asking sync.WaitGroup
	defer asking.Wait()
	defer func() { _ = broker.Close() }()
	go func() {
		<-b.Done()
		_ = broker.Close()
	}()
	for {
		from, err := broker.Accept()
		if err != nil {
			return nil // the stream or ctx ended
		}
		asking.Go(func() {
			defer func() { _ = from.Close() }()
			to, err := b.Dial(ctx, bridge.TokenBroker)
			if err == nil {
				err = errors.Join(bridge.Relay(ctx, from, to), to.Close())
			}
			if err != nil {
				log.Warn("the PC's token broker was not reached", "error", err)
			}
		})
	}
}

// ours is why folder is not one of root's or this account's own that
// gives others none of the rights in closed.
func ours(folder string, closed fs.FileMode) error {
	info, err := os.Stat(folder)
	if err != nil {
		return err
	}
	if by, ok := owner(info); !ok || by != 0 && by != os.Geteuid() {
		return fmt.Errorf("%s belongs to an account that is neither root nor this one", folder)
	}
	if mode := info.Mode().Perm(); mode&closed != 0 {
		return fmt.Errorf("%s is open to other accounts: its mode is %#o", folder, mode)
	}
	return nil
}

// listen serves a Unix socket at path, in a folder that this account
// alone opens, in the place of one of an earlier bridge. It is renamed over
// that one, so that no program finds the path without a socket meanwhile.
func listen(ctx context.Context, path string) (net.Listener, error) {
	if err := ours(filepath.Dir(path), 0o077); err != nil {
		return nil, fmt.Errorf("the folder of the token broker's socket: %w", err)
	}
	beside := path + "." + strconv.Itoa(os.Getpid())
	if err := os.Remove(beside); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the socket of a bridge that was cut off: %w", err)
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", beside)
	if err != nil {
		return nil, fmt.Errorf("serve the token broker's socket: %w", err)
	}
	// By the time this ends, the path may be the socket of a later bridge.
	if u, ok := l.(*net.UnixListener); ok {
		u.SetUnlinkOnClose(false)
	}
	if err := os.Chmod(beside, 0o600); err != nil {
		return nil, errors.Join(fmt.Errorf("narrow the token broker's socket: %w", err), l.Close(), os.Remove(beside))
	}
	if err := os.Rename(beside, path); err != nil {
		return nil, errors.Join(fmt.Errorf("put the token broker's socket in its place: %w", err), l.Close(), os.Remove(beside))
	}
	return l, nil
}

// stdio is the stream over the standard input and output.
type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return errors.Join(os.Stdin.Close(), os.Stdout.Close()) }
