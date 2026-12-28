package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
)

// halfCloser is a connection whose write side ends on its own.
type halfCloser interface {
	net.Conn
	CloseWrite() error
}

// Socket joins each connection to the Unix socket at path.
func Socket(path string) Target {
	return func(ctx context.Context, from net.Conn) error {
		var d net.Dialer
		to, err := d.DialContext(ctx, "unix", path)
		if err != nil {
			return fmt.Errorf("join a socket: %w", err)
		}
		defer func() { _ = to.Close() }()
		return Relay(ctx, from, to)
	}
}

// Relay copies between a and b, each way until its end, and returns once
// both ended. A way that fails ends the other.
func Relay(ctx context.Context, a, b net.Conn) error {
	stop := context.AfterFunc(ctx, func() { _ = errors.Join(a.Close(), b.Close()) })
	defer stop()
	ended := make(chan error, 1)
	way := func(to, from net.Conn) error {
		_, err := io.Copy(to, from)
		half, ok := to.(halfCloser)
		if err != nil || !ok {
			return errors.Join(err, a.Close(), b.Close())
		}
		// The other end may be gone already, which is no failure of this way.
		_ = half.CloseWrite()
		return nil
	}
	go func() { ended <- way(b, a) }()
	return errors.Join(way(a, b), <-ended)
}
