// Package bridge joins the app to a Linux of garam's own on the PC, in
// which the bots work on macOS and Windows (ADR-0477 decisions 17 to
// 20). One stream that the PC opened carries every connection between
// the two: a connection says the name of what it is for, and each side
// joins only the names it was given. No name takes an address or a
// path. Whoever holds the stream is the owner, so what opens it, on
// each side, is the wall.
package bridge

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

// The names a connection is for.
const (
	// Daemon is the daemon's API, the screens of its bots among it.
	Daemon = "daemon"
	// Egress is the control socket of the gateway, or of its keeper.
	Egress = "egress"
	// Lists takes the gateway's lists and what the PC tells of itself,
	// each a whole file (Files).
	Lists = "lists"
	// TokenBroker is the app's token broker, the one name that the Linux
	// opens and the PC joins.
	TokenBroker = "token-broker"
)

// Port is the vsock port the Linux takes the PC's stream at. A program
// needs a capability to listen at one below 1024, so none of a bot's
// answers for the bridge.
const Port = 477

const (
	// hello is what each side says first. A side that says another
	// version is not joined: what the bridge learns to do later has a name
	// of its own, and the version stays.
	greeting = "garam-bridge "
	hello    = greeting + "1\n"
	// maxLine bounds a line of the bridge's own, the name among them.
	maxLine = 64
	// settle bounds the first words of the stream, and of a connection.
	settle = 10 * time.Second
	// maxOpen bounds the connections one side has open at the other.
	maxOpen = 1024
	// maxStreams bounds what yamux holds for both sides, those the other
	// side never ended among it: past it the stream ends.
	maxStreams = 2 * maxOpen
	// ends bounds a connection that this side closed and the other did not.
	ends = 30 * time.Second
	// maxHeard bounds what is kept of another side that is no bridge.
	maxHeard = 1 << 10
)

// ErrNoBridge is another side that is no bridge, such as a program that
// failed to start one: the error has what it said.
var ErrNoBridge = errors.New("the other side is no bridge")

// ErrRefused is a name the other side does not join.
var ErrRefused = errors.New("the other side of the bridge joins no such name")

// ErrNotTaken is a list the other side knows and does not take: what it
// says is wrong, or a later one of its name came before it.
var ErrNotTaken = errors.New("the other side of the bridge does not take the list")

// ErrVersion is another side that speaks another version of the bridge.
var ErrVersion = errors.New("the other side of the bridge is of another version")

// Target takes a connection the other side opened by a name. It owns
// conn until it returns, and ctx ends with the stream.
type Target func(ctx context.Context, conn net.Conn) error

// Side is which end of the stream a Bridge is.
type Side bool

// The PC opened the stream and the Linux took it.
const (
	PC    Side = true
	Linux Side = false
)

// Bridge is one stream that is joined.
type Bridge struct {
	session *yamux.Session
	targets map[string]Target
	log     *slog.Logger
	serving sync.WaitGroup
	slots   chan struct{}
	// said numbers the lists this side puts and removes (Files).
	said atomic.Uint64
	// telling guards paused and resumed, which the next Resume closes.
	telling sync.Mutex
	paused  bool
	resumed chan struct{}
}

// Join says hello over stream and answers the other side's connections
// by targets until ctx or the stream ends. It closes stream, also where
// it fails.
func Join(ctx context.Context, stream io.ReadWriteCloser, side Side, targets map[string]Target, log *slog.Logger) (*Bridge, error) {
	if err := greet(ctx, stream); err != nil {
		return nil, errors.Join(err, stream.Close())
	}
	config := yamux.DefaultConfig()
	// Either transport tells of an end by itself, and one that sleeps
	// with the PC is not dead.
	config.EnableKeepAlive = false
	config.ConnectionWriteTimeout = 30 * time.Second
	config.StreamCloseTimeout = ends
	config.LogOutput = nil
	config.Logger = slog.NewLogLogger(log.Handler(), slog.LevelDebug)
	open := yamux.Server
	if side == PC {
		open = yamux.Client
	}
	session, err := open(&pingless{ReadWriteCloser: stream}, config)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("join the bridge: %w", err), stream.Close())
	}
	b := &Bridge{session: session, targets: targets, log: log, slots: make(chan struct{}, maxOpen), resumed: make(chan struct{})}
	stop := context.AfterFunc(ctx, func() { _ = session.Close() })
	b.serving.Go(func() {
		defer stop()
		b.accept(ctx)
	})
	return b, nil
}

// greet says this side's hello and reads the other's, which may be on
// its way at once.
func greet(ctx context.Context, stream io.ReadWriteCloser) error {
	said, heard := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := io.WriteString(stream, hello)
		said <- err
	}()
	go func() { heard <- hear(stream) }()
	ctx, cancel := context.WithTimeout(ctx, settle)
	defer cancel()
	// What the other side says tells more than that it took nothing.
	for _, done := range []chan error{heard, said} {
		select {
		case err := <-done:
			if err != nil {
				return fmt.Errorf("greet the other side of the bridge: %w", err)
			}
		case <-ctx.Done():
			return fmt.Errorf("greet the other side of the bridge: %w", ctx.Err())
		}
	}
	return nil
}

// hear reads the other side's hello.
func hear(stream io.Reader) error {
	heard := make([]byte, len(hello))
	n, err := io.ReadFull(stream, heard)
	switch {
	case !strings.HasPrefix(string(heard[:n]), greeting[:min(n, len(greeting))]):
		more, _ := io.ReadAll(io.LimitReader(stream, maxHeard))
		return fmt.Errorf("%w: it says %q", ErrNoBridge, append(heard[:n], more...))
	case err == nil && string(heard) != hello:
		return fmt.Errorf("%w: it says %q", ErrVersion, heard)
	}
	return err
}

// Dial opens a connection to what the other side joins name to. It is
// ErrRefused where it joins none.
func (b *Bridge) Dial(ctx context.Context, name string) (net.Conn, error) {
	c, err := b.open(ctx)
	if err != nil {
		return nil, fmt.Errorf("open %s over the bridge: %w", name, err)
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(settle))
	answer := make([]byte, 1)
	_, err = io.WriteString(c, name+"\n")
	if err == nil {
		_, err = io.ReadFull(c, answer)
	}
	if err == nil && answer[0] != joined {
		err = ErrRefused
	}
	if err == nil {
		err = errors.Join(c.SetDeadline(time.Time{}), ctx.Err())
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open %s over the bridge: %w", name, err), c.Close())
	}
	return c, nil
}

// open is OpenStream, which waits where the other side takes no more,
// until ctx ends.
func (b *Bridge) open(ctx context.Context) (*conn, error) {
	ctx, cancel := context.WithTimeout(ctx, settle)
	defer cancel()
	type opening struct {
		stream *yamux.Stream
		err    error
	}
	opened := make(chan opening, 1)
	go func() {
		stream, err := b.session.OpenStream()
		opened <- opening{stream, err}
	}()
	select {
	case o := <-opened:
		return &conn{Stream: o.stream}, o.err
	case <-ctx.Done():
		go func() {
			if o := <-opened; o.err == nil {
				_ = o.stream.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// The answers to a name and to a list.
const (
	joined   = '+'
	refused  = '-'
	notTaken = '!'
)

func (b *Bridge) accept(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Nobody would answer a stream that goes on after this.
	defer func() { _ = b.session.Close() }()
	for {
		stream, err := b.session.AcceptStream()
		if err != nil {
			return
		}
		if b.session.NumStreams() > maxStreams {
			b.log.Error("the bridge ends: the other side leaves too many connections open")
			return
		}
		select {
		case b.slots <- struct{}{}:
		default:
			b.log.Warn("the bridge has too many connections open")
			_ = (&conn{Stream: stream}).Close()
			continue
		}
		b.serving.Go(func() {
			defer func() { <-b.slots }()
			b.serve(ctx, &conn{Stream: stream})
		})
	}
}

func (b *Bridge) serve(ctx context.Context, c *conn) {
	defer func() { _ = c.Close() }()
	name, err := readName(c)
	if err != nil {
		b.log.Warn("a connection of the bridge names nothing", "error", err)
		return
	}
	target, ok := b.targets[name]
	if !ok {
		b.log.Warn("the bridge refuses a name", "name", name)
		_, _ = c.Write([]byte{refused})
		return
	}
	if _, err := c.Write([]byte{joined}); err != nil {
		return
	}
	_ = c.SetDeadline(time.Time{})
	if err := target(ctx, c); err != nil {
		b.log.Warn("a connection of the bridge ended", "name", name, "error", err)
	}
}

// Done is closed once the stream has ended.
func (b *Bridge) Done() <-chan struct{} { return b.session.CloseChan() }

// Close ends the stream and every connection on it, and waits for the
// targets.
func (b *Bridge) Close() error {
	err := b.session.Close()
	b.serving.Wait()
	return err
}

// conn is a connection of the bridge. What yamux calls the close of a
// stream ends its writing alone, which the bridge does not offer: a
// connection that stays so is cut after ends, and the cut looks like an
// end to its reader.
type conn struct{ *yamux.Stream }

// Close ends both sides: nothing more is read either.
func (c *conn) Close() error {
	err := c.Stream.Close()
	return errors.Join(err, c.SetReadDeadline(time.Now()))
}

// readName reads the name a connection is for, for as long as settle. The
// deadline stays for the answer.
func readName(c net.Conn) (string, error) {
	if err := c.SetDeadline(time.Now().Add(settle)); err != nil {
		return "", err
	}
	return readLine(c)
}

// readLine reads one short line byte by byte, so that nothing behind it
// is taken from r.
func readLine(r io.Reader) (string, error) {
	line, err := bufio.NewReaderSize(io.LimitReader(oneByte{r}, maxLine), 16).ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read a line of the bridge: %w", err)
	}
	return strings.TrimSuffix(line, "\n"), nil
}

type oneByte struct{ r io.Reader }

func (o oneByte) Read(p []byte) (int, error) { return o.r.Read(p[:min(len(p), 1)]) }
