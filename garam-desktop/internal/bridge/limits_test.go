package bridge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hashicorp/yamux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hostile joins a bridge of the PC to a side that speaks yamux by itself.
func hostile(t *testing.T, targets map[string]Target) (*Bridge, *yamux.Session, net.Conn) {
	t.Helper()
	dir, err := os.MkdirTemp("", "b") // a path with room for a socket on every system
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	l, err := net.Listen("unix", filepath.Join(dir, "s"))
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	pc, err := net.Dial("unix", l.Addr().String())
	require.NoError(t, err)
	linux, err := l.Accept()
	require.NoError(t, err)
	go func() { _, _ = io.WriteString(linux, hello) }()
	b, err := Join(t.Context(), pc, PC, targets, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	_, err = io.ReadFull(linux, make([]byte, len(hello)))
	require.NoError(t, err)
	config := yamux.DefaultConfig()
	config.EnableKeepAlive, config.LogOutput = false, io.Discard
	session, err := yamux.Server(linux, config)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = session.Close(), b.Close() })
	return b, session, linux
}

func ended(b *Bridge) bool {
	select {
	case <-b.Done():
		return true
	case <-time.After(20 * time.Second):
		return false
	}
}

// A side that is refused and never ends its part leaves no more behind
// than the bridge bounds: the stream ends.
func TestBridge_EndsWhereTheOtherSideEndsNoConnection(t *testing.T) {
	b, session, _ := hostile(t, nil)
	opened := 0
	for ; opened < 2*maxStreams; opened++ {
		stream, err := session.OpenStream()
		if err != nil {
			break
		}
		if _, err := io.WriteString(stream, "nothing\n"); err != nil {
			break
		}
		// The refusal is read and the connection left as it is.
		_, _ = stream.Read(make([]byte, 1))
	}
	require.True(t, ended(b))
	assert.InDelta(t, maxStreams, opened, 300)
}

// Past the most, a connection is closed and those that are open go on.
func TestBridge_JoinsNoMoreConnectionsThanItsMost(t *testing.T) {
	// The targets wait and do not read: a thousand readers of yamux spin
	// from the end of their stream until it has closed each.
	over := make(chan struct{})
	b, session, _ := hostile(t, map[string]Target{"hold": func(context.Context, net.Conn) error {
		<-over
		return nil
	}})
	defer close(over)
	var first *yamux.Stream
	for range maxOpen {
		stream, err := session.OpenStream()
		require.NoError(t, err)
		_, err = io.WriteString(stream, "hold\n")
		require.NoError(t, err)
		answer := make([]byte, 1)
		_, err = io.ReadFull(stream, answer)
		require.NoError(t, err)
		require.Equal(t, "+", string(answer))
		if first == nil {
			first = stream
		}
	}
	stream, err := session.OpenStream()
	require.NoError(t, err)
	_, _ = io.WriteString(stream, "hold\n")
	_, err = io.ReadFull(stream, make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, first.SetReadDeadline(time.Now().Add(50*time.Millisecond)))
	_, err = first.Read(make([]byte, 1))
	require.ErrorIs(t, err, yamux.ErrTimeout, "it is open")
	assert.False(t, b.session.IsClosed())
}

func TestBridge_EndsAtAPing(t *testing.T) {
	b, session, _ := hostile(t, nil)
	go func() { _, _ = session.Ping() }()
	require.True(t, ended(b))
}

// The frames are told apart wherever the reads cut them, and a ping that
// stands in the data is data.
func TestPingless_TellsAPingFromItsDataHoweverItIsCut(t *testing.T) {
	data := []byte{0, typeData, 0, 1, 0, 0, 0, 1, 0, 0, 0, headerSize}
	window := []byte{0, 1, 0, 1, 0, 0, 0, 1, 0, 4, 0, 0}
	ping := []byte{0, typePing, 0, 1, 0, 0, 0, 0, 0, 0, 0, 7}
	fine := bytes.Join([][]byte{window, data, ping, window, data, ping}, nil)
	for size := 1; size <= len(fine); size++ {
		p := &pingless{ReadWriteCloser: only{bytes.NewReader(append(bytes.Clone(fine), ping...))}}
		var got int
		var err error
		for err == nil {
			var n int
			n, err = p.Read(make([]byte, size))
			got += n
		}
		require.ErrorIs(t, err, errPing, size)
		assert.LessOrEqual(t, len(fine)-size, got)
	}
}

type only struct{ io.Reader }

func (only) Write(p []byte) (int, error) { return len(p), nil }
func (only) Close() error                { return nil }

// yamux waits to open a connection past those the other side has not
// answered: a dial ends with its context there too.
func TestDial_EndsWithItsContextWhereTheOtherSideTakesNoMore(t *testing.T) {
	pc, linux := net.Pipe()
	defer func() { _ = linux.Close() }()
	go func() { _, _ = io.WriteString(linux, hello); _, _ = io.Copy(io.Discard, linux) }()
	b, err := Join(t.Context(), pc, PC, nil, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	defer func() { _ = b.Close() }()
	began := time.Now()
	for range yamux.DefaultConfig().AcceptBacklog + 10 {
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		_, err := b.Dial(ctx, Daemon)
		cancel()
		require.Error(t, err)
	}
	assert.Less(t, time.Since(began), settle)
}

func TestJoin_EndsWithItsContext(t *testing.T) {
	pc, linux := net.Pipe()
	defer func() { _ = linux.Close() }()
	go func() { _, _ = io.WriteString(linux, hello); _, _ = io.Copy(io.Discard, linux) }()
	ctx, cancel := context.WithCancel(t.Context())
	b, err := Join(ctx, pc, PC, nil, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	assert.False(t, b.session.IsClosed())
	cancel()
	require.True(t, ended(b))
}

// The first words are waited for so long and no longer, of the stream and
// of a connection.
func TestSettle_BoundsTheFirstWords(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc, linux := net.Pipe()
		defer func() { _ = linux.Close() }()
		go func() { _, _ = io.Copy(io.Discard, linux) }()
		began := time.Now()
		_, err := Join(t.Context(), pc, PC, nil, slog.New(slog.DiscardHandler))
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, settle, time.Since(began))
	})
	synctest.Test(t, func(t *testing.T) {
		here, there := net.Pipe()
		defer func() { _, _ = here.Close(), there.Close() }()
		began := time.Now()
		_, err := readName(here)
		require.ErrorIs(t, err, os.ErrDeadlineExceeded)
		assert.Equal(t, settle, time.Since(began))
	})
}

// failsOnce is a listener whose first connection cannot be taken.
type failsOnce struct {
	net.Listener
	failed bool
}

func (l *failsOnce) Accept() (net.Conn, error) {
	if !l.failed {
		l.failed = true
		return nil, errors.New("too many open files")
	}
	return l.Listener.Accept()
}

func TestOffer_GoesOnAfterAConnectionItCouldNotTake(t *testing.T) {
	defer func(was func(net.Conn) (int, error)) { peerUID = was }(peerUID)
	peerUID = func(net.Conn) (int, error) { return os.Geteuid(), nil }
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	came, over := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		offer(t.Context(), &failsOnce{Listener: l}, func(context.Context, net.Conn) error { close(came); return nil }, slog.New(slog.DiscardHandler))
	}()
	c, err := net.Dial("tcp", l.Addr().String())
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	for _, done := range []chan struct{}{came, over} {
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("it did not go on, or did not end")
		}
		_ = l.Close()
	}
}

func TestPass_WaitsForNoAppThatSaysNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here, there := net.Pipe()
		defer func() { _, _ = here.Close(), there.Close() }()
		began := time.Now()
		require.ErrorIs(t, (&Bridge{}).pass(t.Context(), here), os.ErrDeadlineExceeded)
		assert.Equal(t, settle, time.Since(began))
	})
}
