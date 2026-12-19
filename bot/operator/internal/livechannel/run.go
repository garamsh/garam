package livechannel

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
)

// The back-off between channels (CH-5): from minBackoff, doubling to maxBackoff, and back to
// minBackoff after a channel that stayed open stableAfter.
const (
	minBackoff  = time.Second
	maxBackoff  = 60 * time.Second
	stableAfter = 60 * time.Second
)

// Config is what the channel is kept open with.
type Config struct {
	// Dial opens the channel's byte stream under a token.
	Dial func(ctx context.Context, token string) (net.Conn, error)
	// Token answers the cluster's token, and Invalidate drops one garam refused (AUTH-3).
	Token      func(ctx context.Context) (string, error)
	Invalidate func(token string)
	// Handler serves the calls the channel carries.
	Handler http.Handler
	Log     *slog.Logger
	// Now and Sleep default to the clock and a timer.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
}

// Run keeps the channel open until ctx ends, opening it again after every end, and returns only
// ctx's error: nothing the channel does stops the connector's other work (CH-12).
func Run(ctx context.Context, cfg Config) error {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleep
	}
	backoff := minBackoff
	for {
		opened, err := serveOnce(ctx, cfg)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !opened.IsZero() && cfg.Now().Sub(opened) >= stableAfter {
			backoff = minBackoff
		}
		if err != nil {
			cfg.Log.Warn("the live channel could not be opened", "error", err, "retryIn", backoff)
		} else {
			cfg.Log.Info("the live channel ended", "retryIn", backoff)
		}
		wait := backoff
		if t, ok := errors.AsType[throttled](err); ok {
			wait = max(wait, t.wait)
		}
		if err := cfg.Sleep(ctx, wait); err != nil {
			return err
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// serveOnce opens the channel, retrying once under a fresh token after a 401, and serves on it until
// it ends. It answers when it opened, zero where it did not.
func serveOnce(ctx context.Context, cfg Config) (time.Time, error) {
	conn, err := dial(ctx, cfg)
	if errors.Is(err, errRefused) {
		conn, err = dial(ctx, cfg)
	}
	if err != nil {
		return time.Time{}, err
	}
	opened := cfg.Now()
	cfg.Log.Info("the live channel is open")
	serve(ctx, conn, cfg.Handler)
	return opened, nil
}

// dial opens the byte stream under the cluster's token, dropping the token where garam refused it.
func dial(ctx context.Context, cfg Config) (net.Conn, error) {
	token, err := cfg.Token(ctx)
	if err != nil {
		return nil, err
	}
	conn, err := cfg.Dial(ctx, token)
	if errors.Is(err, errRefused) {
		cfg.Invalidate(token)
	}
	return conn, err
}

// serve runs HTTP/2 on conn, the connector in the server's role (CH-2), until the channel or ctx ends.
func serve(ctx context.Context, conn net.Conn, handler http.Handler) {
	one := newOneConn(conn)
	stop := context.AfterFunc(ctx, func() { _ = one.Close() })
	defer stop()
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	server := &http.Server{
		Handler:     handler,
		Protocols:   protocols,
		HTTP2:       &http.HTTP2Config{SendPingTimeout: v1alpha2.PingAfter, PingTimeout: v1alpha2.PingTimeout},
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	_ = server.Serve(one)
	_ = conn.Close()
}

// oneConn is the listener of a single connection: it answers conn once, then waits for conn to close
// and ends the server that holds it.
type oneConn struct {
	conn     net.Conn
	accepted chan net.Conn
	closed   chan struct{}
	once     sync.Once
}

func newOneConn(conn net.Conn) *oneConn {
	accepted := make(chan net.Conn, 1)
	accepted <- conn
	return &oneConn{conn: conn, accepted: accepted, closed: make(chan struct{})}
}

// Accept answers the connection, wrapped to end the listener when it closes, and then waits for that.
func (o *oneConn) Accept() (net.Conn, error) {
	select {
	case conn := <-o.accepted:
		return closeNotifier{Conn: conn, closed: o}, nil
	case <-o.closed:
		return nil, net.ErrClosed
	}
}

// Close ends the listener and closes the connection.
func (o *oneConn) Close() error {
	o.once.Do(func() { close(o.closed) })
	return o.conn.Close()
}

// Addr is the connection's local address.
func (o *oneConn) Addr() net.Addr { return o.conn.LocalAddr() }

// closeNotifier ends its listener when the connection is closed.
type closeNotifier struct {
	net.Conn
	closed *oneConn
}

func (c closeNotifier) Close() error { return c.closed.Close() }

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
