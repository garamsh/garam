package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
)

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

// Relay copies between a and b, both ways, until either ends or fails,
// and closes both.
func Relay(ctx context.Context, a, b net.Conn) error {
	stop := context.AfterFunc(ctx, func() { _ = errors.Join(a.Close(), b.Close()) })
	defer stop()
	ended := make(chan error, 1)
	way := func(to, from net.Conn) error {
		_, err := io.Copy(to, from)
		_, _ = a.Close(), b.Close()
		return err
	}
	go func() { ended <- way(b, a) }()
	first := way(a, b)
	second := <-ended
	// The way that ended last was cut by the other's end.
	if first == nil || second == nil {
		return nil
	}
	return errors.Join(first, second)
}
