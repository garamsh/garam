package bridge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// brokerWait is how long a question for a token waits for the app that
// answers it: longer than an app takes to be replaced.
const brokerWait = time.Minute

// acceptAgain is how long a socket waits after a connection it could not
// take.
const acceptAgain = 200 * time.Millisecond

// peerUID is whose process is at the other end. It is a variable for the
// tests.
var peerUID = v1alpha1.PeerUID

// Folder is where the process that holds the bridge on the PC gives the
// app the Linux's ends, each a Unix socket, and where the app answers for
// its token broker. It outlives an app that is replaced. The folder is
// the person's alone: whoever connects there is the owner.
type Folder string

// Daemon is the socket of the daemon's API.
func (f Folder) Daemon() string { return filepath.Join(string(f), Daemon) }

// Egress is the gateway's control socket.
func (f Folder) Egress() string { return filepath.Join(string(f), Egress) }

// TokenBroker is the socket the app answers for its token broker at.
func (f Folder) TokenBroker() string { return filepath.Join(string(f), TokenBroker) }

func (f Folder) lists() string { return filepath.Join(string(f), Lists) }

// DialDaemon reaches the daemon's API, in a folder that is the person's
// alone.
func (f Folder) DialDaemon(ctx context.Context) (net.Conn, error) { return f.dial(ctx, f.Daemon()) }

// Put has the Linux hold content as the gateway's list name.
func (f Folder) Put(ctx context.Context, name string, content []byte) error {
	return f.list(ctx, list{name: name, content: content})
}

// Remove has the Linux hold no list name of the gateway's.
func (f Folder) Remove(ctx context.Context, name string) error {
	return f.list(ctx, list{name: name, remove: true})
}

// list says l to the holder, which numbers it among those of every app.
func (f Folder) list(ctx context.Context, l list) error {
	c, err := f.dial(ctx, f.lists())
	if err != nil {
		return fmt.Errorf("give the list %s over the bridge: %w", l.name, err)
	}
	return send(ctx, c, l.name, func() (list, error) { return l, nil })
}

// dial reaches the socket at path in f, which is the person's alone: in
// any other folder it may be anyone's.
func (f Folder) dial(ctx context.Context, path string) (net.Conn, error) {
	if err := Ours(string(f), 0o077); err != nil {
		return nil, fmt.Errorf("the folder of a socket: %w", err)
	}
	var d net.Dialer
	return d.DialContext(ctx, "unix", path)
}

// Targets are what the Linux may open on the PC: the token broker that the
// app answers for in f, and nothing else.
func (f Folder) Targets() map[string]Target {
	return map[string]Target{TokenBroker: func(ctx context.Context, from net.Conn) error {
		if err := Ours(string(f), 0o077); err != nil {
			return fmt.Errorf("the folder of the app's token broker: %w", err)
		}
		to, err := f.dial(ctx, f.TokenBroker())
		for until := time.Now().Add(brokerWait); err != nil && time.Now().Before(until); {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			to, err = f.dial(ctx, f.TokenBroker())
		}
		if err != nil {
			return fmt.Errorf("reach the app's token broker: %w", err)
		}
		defer func() { _ = to.Close() }()
		return Relay(ctx, from, to)
	}}
}

// Offer serves the Linux's ends in f until ctx or the bridge ends. A list
// of what the PC tells of itself is not taken there: the holder tells it.
func (b *Bridge) Offer(ctx context.Context, f Folder) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	serve := map[string]Target{Daemon: b.through(Daemon), Egress: b.through(Egress), Lists: b.pass}
	var serving sync.WaitGroup
	defer serving.Wait()
	for name, target := range serve {
		l, err := Listen(ctx, filepath.Join(string(f), name))
		if err != nil {
			cancel()
			return err
		}
		context.AfterFunc(ctx, func() { _ = l.Close() })
		serving.Go(func() { offer(ctx, l, target, b.log.With("name", name)) })
	}
	select {
	case <-ctx.Done():
	case <-b.Done():
	}
	cancel()
	return nil
}

func offer(ctx context.Context, l net.Listener, target Target, log *slog.Logger) {
	var serving sync.WaitGroup
	defer serving.Wait()
	for {
		c, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			// As where the process has its most files open.
			log.Warn("a connection of the app was not taken", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(acceptAgain):
			}
			continue
		}
		serving.Go(func() {
			defer func() { _ = c.Close() }()
			// The folder keeps others out, but for what its mode does not say,
			// such as an access list of macOS.
			if uid, err := peerUID(c); err != nil || uid != os.Geteuid() {
				log.Warn("a connection that is not the person's was refused", "uid", uid, "error", err)
				return
			}
			if err := target(ctx, c); err != nil && !errors.Is(err, context.Canceled) {
				log.Warn("the app did not reach garam's Linux", "error", err)
			}
		})
	}
}

// through joins each connection to the Linux's name.
func (b *Bridge) through(name string) Target {
	return func(ctx context.Context, from net.Conn) error {
		to, err := b.Dial(ctx, name)
		if err != nil {
			return err
		}
		return Relay(ctx, from, to)
	}
}

// pass takes a list from the app and has the Linux hold it.
func (b *Bridge) pass(ctx context.Context, from net.Conn) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	context.AfterFunc(ctx, func() { _ = from.Close() })
	if err := from.SetReadDeadline(time.Now().Add(settle)); err != nil {
		return err
	}
	var number uint64
	return receive(from, func(name string) error {
		if !gatewayList.MatchString(name) {
			return fmt.Errorf("%w: the app gives no list %q", ErrRefused, name)
		}
		// Now, and not once the Linux asks: an app that gave this one up may
		// have said the next by then.
		number = b.said.Add(1)
		return nil
	}, func(l list) error {
		if err := from.SetReadDeadline(time.Time{}); err != nil {
			return err
		}
		go func() {
			// The app says nothing more, so this is its end.
			_, _ = from.Read(make([]byte, 1))
			cancel()
		}()
		l.number = number
		return b.give(ctx, l)
	})
}
