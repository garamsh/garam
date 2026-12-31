package bridge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"sync"
	"time"
)

// brokerWait is how long a question for a token waits for the app that
// answers it: longer than an app takes to be replaced.
const brokerWait = time.Minute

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

// Put has the Linux hold content as the gateway's list name.
func (f Folder) Put(ctx context.Context, name string, content []byte) error {
	return f.list(ctx, name, len(content), content)
}

// Remove has the Linux hold no list name of the gateway's.
func (f Folder) Remove(ctx context.Context, name string) error {
	return f.list(ctx, name, removed, nil)
}

func (f Folder) list(ctx context.Context, name string, size int, content []byte) error {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", f.lists())
	if err != nil {
		return fmt.Errorf("give the list %s over the bridge: %w", name, err)
	}
	// The holder numbers it anew, among those of every app.
	return send(ctx, c, name, func() (string, error) { return fmt.Sprintf("0 %d\n%s", size, content), nil })
}

// Targets are what the Linux may open on the PC: the token broker that the
// app answers for in f, and nothing else.
func (f Folder) Targets() map[string]Target {
	return map[string]Target{TokenBroker: func(ctx context.Context, from net.Conn) error {
		var d net.Dialer
		to, err := d.DialContext(ctx, "unix", f.TokenBroker())
		for until := time.Now().Add(brokerWait); err != nil && time.Now().Before(until); {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			to, err = d.DialContext(ctx, "unix", f.TokenBroker())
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
		if err != nil {
			return
		}
		serving.Go(func() {
			defer func() { _ = c.Close() }()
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
	stop := context.AfterFunc(ctx, func() { _ = from.Close() })
	defer stop()
	return receive(from, func(name string) error {
		if !gatewayList.MatchString(name) {
			return fmt.Errorf("the app gives no list %q", name)
		}
		return nil
	}, func(l list) error {
		if l.remove {
			return b.Remove(ctx, l.name)
		}
		return b.Put(ctx, l.name, l.content)
	})
}
