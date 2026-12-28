// Command garam-linux-bridge is the end of the bridge (package bridge)
// in a Linux of garam's own on a PC. With --vsock-port it takes the
// stream from the PC over virtio-vsock, as on macOS. Without it the
// stream is its standard input and output, as `wsl.exe` gives them on
// Windows.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/mdlayher/vsock"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

type config struct {
	port                                uint
	daemon, egress, broker, lists, told string
}

func main() {
	var c config
	flag.UintVar(&c.port, "vsock-port", 0, "the vsock port the PC opens; unset, the stream is the standard input and output")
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
	if c.port == 0 {
		return serve(ctx, stdio{}, c, log)
	}
	l, err := vsock.Listen(uint32(c.port), nil) //nolint:gosec // a port out of range is refused by the kernel
	if err != nil {
		return fmt.Errorf("listen for the PC: %w", err)
	}
	return fromPC(ctx, l, func(ctx context.Context, stream net.Conn) {
		if err := serve(ctx, stream, c, log); err != nil {
			log.Warn("the PC's stream ended", "error", err)
		}
	}, log)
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

// listen serves a Unix socket at path, in a folder that this account
// alone opens, in the place of one that an earlier bridge left.
func listen(ctx context.Context, path string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove the socket of an earlier bridge: %w", err)
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err == nil {
		err = os.Chmod(path, 0o600)
	}
	if err != nil {
		if l != nil {
			err = errors.Join(err, l.Close())
		}
		return nil, fmt.Errorf("serve the token broker's socket: %w", err)
	}
	return l, nil
}

// stdio is the stream over the standard input and output.
type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return errors.Join(os.Stdin.Close(), os.Stdout.Close()) }
