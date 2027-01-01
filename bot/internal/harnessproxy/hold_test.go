package harnessproxy

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tool is a tool's server at a socket that its test ends and starts again.
type tool struct {
	socket, token string
	made          atomic.Int32
}

// direct reads no environment's proxy, which is read once a process and is another test's to set.
var direct = &http.Client{Transport: &http.Transport{}}

func newTool(t *testing.T) *tool {
	t.Helper()
	dir, err := os.MkdirTemp("", "tool")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	s := &tool{socket: filepath.Join(dir, "s"), token: filepath.Join(dir, "token")}
	s.write(t, "old")

	return s
}

func (s *tool) write(t *testing.T, token string) {
	t.Helper()
	require.NoError(t, os.WriteFile(s.token, []byte(token+"\n"), 0o600))
}

// leave leaves the socket of a server that ended.
func (s *tool) leave(t *testing.T) {
	t.Helper()
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: s.socket, Net: "unix"})
	require.NoError(t, err)
	listener.SetUnlinkOnClose(false)
	require.NoError(t, listener.Close())
}

// serve answers a call of token with its body, and every other with 401.
func (s *tool) serve(t *testing.T, token string) {
	t.Helper()
	// It takes the ended server's place at once, as the daemon's does: a call that finds no socket is answered
	// that the tool is gone, and is not held.
	staged := s.socket + ".new"
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: staged, Net: "unix"})
	require.NoError(t, err)
	listener.SetUnlinkOnClose(false)
	require.NoError(t, os.Rename(staged, s.socket))
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		s.made.Add(1)
		_, _ = w.Write(body)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
}

type answer struct {
	status int
	body   string
	err    error
}

// proxy is a proxy of the tool, whose waits are short.
func (s *tool) proxy(t *testing.T, limit time.Duration) (*Proxy, *holder) {
	t.Helper()
	p, err := StartSocket(s.socket, s.token, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(p.Close)
	h, ok := p.carrier.(*holder)
	require.True(t, ok)
	h.limit, h.poll = limit, 5*time.Millisecond

	return p, h
}

// call makes a call through p.
func call(ctx context.Context, p *Proxy) <-chan answer {
	answers := make(chan answer, 1)
	go func() {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.URL()+"/", strings.NewReader("call"))
		res, err := direct.Do(req)
		if err != nil {
			answers <- answer{err: err}
			return
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		answers <- answer{res.StatusCode, string(body), err}
	}()

	return answers
}

// send makes a call through a proxy of the tool, whose waits are short.
func (s *tool) send(ctx context.Context, t *testing.T, limit time.Duration) <-chan answer {
	t.Helper()
	p, _ := s.proxy(t, limit)

	return call(ctx, p)
}

func waits(t *testing.T, answers <-chan answer) {
	t.Helper()
	select {
	case got := <-answers:
		t.Fatalf("the call did not wait: %+v", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func answered(t *testing.T, answers <-chan answer) answer {
	t.Helper()
	select {
	case got := <-answers:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("the call has no answer")
		return answer{}
	}
}

func TestStartSocket_ACallWaitsForTheServerAndForItsNewToken(t *testing.T) {
	s := newTool(t)
	s.leave(t)
	answers := s.send(t.Context(), t, time.Minute)
	waits(t, answers)
	s.serve(t, "new")
	waits(t, answers)
	s.write(t, "new")
	assert.Equal(t, answer{status: http.StatusOK, body: "call"}, answered(t, answers))
	assert.EqualValues(t, 1, s.made.Load())
}

func TestStartSocket_AToolThatIsGoneIsNotWaitedFor(t *testing.T) {
	s := newTool(t)
	assert.Equal(t, http.StatusBadGateway, answered(t, s.send(t.Context(), t, time.Minute)).status)
}

func TestStartSocket_ACallWaitsNoLongerThanItsLimitOrItsCaller(t *testing.T) {
	s := newTool(t)
	s.serve(t, "new")
	assert.Equal(t, http.StatusBadGateway, answered(t, s.send(t.Context(), t, 50*time.Millisecond)).status, "the token stays refused")
	require.NoError(t, os.Remove(s.socket))
	s.leave(t)
	assert.Equal(t, http.StatusBadGateway, answered(t, s.send(t.Context(), t, 50*time.Millisecond)).status, "nobody listens")
	ctx, cancel := context.WithCancel(t.Context())
	answers := s.send(ctx, t, time.Minute)
	waits(t, answers)
	cancel()
	assert.ErrorIs(t, answered(t, answers).err, context.Canceled)
}

func TestHolder_MakesNoCallTwice(t *testing.T) {
	s := newTool(t)
	listener, err := net.Listen("unix", s.socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	var took atomic.Int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			// It asks for the body, reads it, and ends with no answer.
			buf := make([]byte, 4096)
			_, _ = conn.Read(buf)
			_, _ = io.WriteString(conn, "HTTP/1.1 100 Continue\r\n\r\n")
			_, _ = conn.Read(buf)
			took.Add(1)
			_ = conn.Close()
		}
	}()
	assert.Equal(t, http.StatusBadGateway, answered(t, s.send(t.Context(), t, time.Minute)).status)
	assert.EqualValues(t, 1, took.Load())
}

func TestStartSocket_TellsTheCallerOfNoContinueItDidNotAskFor(t *testing.T) {
	s := newTool(t)
	s.serve(t, "old")
	told := make(chan int, 1)
	ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{Got1xxResponse: func(code int, _ textproto.MIMEHeader) error {
		told <- code
		return nil
	}})
	assert.Equal(t, http.StatusOK, answered(t, s.send(ctx, t, time.Minute)).status)
	assert.Empty(t, told)
}

// slow is a server that asks for a call's body only so long after it took the call, and counts the bodies it was
// sent and those it was sent unasked.
func (s *tool) slow(t *testing.T, asks time.Duration) (sent, unasked *atomic.Int32) {
	t.Helper()
	listener, err := net.Listen("unix", s.socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	sent, unasked = &atomic.Int32{}, &atomic.Int32{}
	answer := func(conn net.Conn) {
		defer conn.Close()
		buf := make([]byte, 4096)
		if _, err := conn.Read(buf); err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(asks))
		if n, _ := conn.Read(buf); n > 0 {
			unasked.Add(1)
			return
		}
		_ = conn.SetReadDeadline(time.Time{})
		_, _ = io.WriteString(conn, "HTTP/1.1 100 Continue\r\n\r\n")
		if n, _ := conn.Read(buf); n > 0 {
			sent.Add(1)
			_, _ = io.WriteString(conn, "HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n")
		}
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go answer(conn)
		}
	}()

	return sent, unasked
}

func TestStartSocket_TheBodyWaitsForAServerThatAsksLate(t *testing.T) {
	s := newTool(t)
	sent, unasked := s.slow(t, 300*time.Millisecond)
	answers := s.send(t.Context(), t, time.Minute)
	waits(t, answers)
	assert.Equal(t, http.StatusNoContent, answered(t, answers).status)
	assert.EqualValues(t, 1, sent.Load())
	assert.Zero(t, unasked.Load())
}

// full serves a server that answers 429 the first times, after as Retry-After says, and then takes the call.
func (s *tool) full(t *testing.T, times int32, after string) *atomic.Int32 {
	t.Helper()
	listener, err := net.Listen("unix", s.socket)
	require.NoError(t, err)
	asked := &atomic.Int32{}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) <= times {
			w.Header().Set("Retry-After", after)
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_, _ = w.Write(body)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	return asked
}

func TestStartSocket_ACallThatFindsTheServerFullIsMadeAsItSays(t *testing.T) {
	s := newTool(t)
	asked := s.full(t, 1, "1")
	start := time.Now()
	assert.Equal(t, answer{status: http.StatusOK, body: "call"}, answered(t, s.send(t.Context(), t, time.Minute)))
	assert.EqualValues(t, 2, asked.Load())
	assert.GreaterOrEqual(t, time.Since(start), time.Second)

	s = newTool(t)
	s.full(t, 100, "1")
	assert.Equal(t, http.StatusTooManyRequests, answered(t, s.send(t.Context(), t, 50*time.Millisecond)).status, "it waits no longer than its limit")
	s = newTool(t)
	asked = s.full(t, 100, "")
	assert.Equal(t, http.StatusTooManyRequests, answered(t, s.send(t.Context(), t, time.Minute)).status, "one that says no time is an answer")
	assert.EqualValues(t, 1, asked.Load())
}

func TestHolder_SendsNoBodyThatWasNotAskedFor(t *testing.T) {
	s := newTool(t)
	sent, unasked := s.slow(t, 300*time.Millisecond)
	h := newHolder(s.socket, s.token, slog.New(slog.DiscardHandler))
	h.limit = 50 * time.Millisecond
	h.base.(*http.Transport).ExpectContinueTimeout = 100 * time.Millisecond
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://tool/", strings.NewReader("call"))
	require.NoError(t, err)
	response, err := h.RoundTrip(r)
	if err == nil {
		_ = response.Body.Close()
	}
	require.ErrorIs(t, err, errNotAsked)
	time.Sleep(400 * time.Millisecond)
	assert.Zero(t, sent.Load())
	assert.Zero(t, unasked.Load())
}

// A call that waits when its run ends is not made, whatever token the next run has.
func TestBeginRun_ACallRefusedInOneRunIsNotMadeAfterIt(t *testing.T) {
	s := newTool(t)
	s.serve(t, "new")
	p, _ := s.proxy(t, time.Minute)
	end := BeginRun(map[string]*Proxy{"t": p})
	ctx, cancel := context.WithCancel(t.Context())
	answers := call(ctx, p)
	waits(t, answers)
	// Its client is gone, as one whose run is stopped.
	cancel()
	answered(t, answers)

	end()
	s.write(t, "new")

	time.Sleep(200 * time.Millisecond)
	assert.Zero(t, s.made.Load())
}

func TestBeginRun_ACallThatWaitsIsAnsweredWhenItsRunEnds(t *testing.T) {
	s := newTool(t)
	s.serve(t, "new")
	p, _ := s.proxy(t, time.Minute)
	end := BeginRun(map[string]*Proxy{"t": p})
	answers := call(t.Context(), p)
	waits(t, answers)

	end()
	s.write(t, "new")

	assert.Equal(t, http.StatusBadGateway, answered(t, answers).status)
	time.Sleep(200 * time.Millisecond)
	assert.Zero(t, s.made.Load())
	// The control: in the next run a call is made.
	BeginRun(map[string]*Proxy{"t": p})
	assert.Equal(t, answer{status: http.StatusOK, body: "call"}, answered(t, call(t.Context(), p)))
}

func TestBeginRun_ACallThatFindsTheServerFullIsNotTriedAfterItsRun(t *testing.T) {
	s := newTool(t)
	asked := s.full(t, 1, "1")
	p, _ := s.proxy(t, time.Minute)
	end := BeginRun(map[string]*Proxy{"t": p})
	answers := call(t.Context(), p)
	waits(t, answers)

	end()
	s.write(t, "new")

	assert.Equal(t, http.StatusBadGateway, answered(t, answers).status)
	time.Sleep(1200 * time.Millisecond)
	assert.EqualValues(t, 1, asked.Load())
}

func TestBeginRun_ACallBetweenRunsDoesNotWait(t *testing.T) {
	s := newTool(t)
	s.serve(t, "new")
	p, _ := s.proxy(t, time.Minute)
	BeginRun(map[string]*Proxy{"t": p})()
	assert.Equal(t, http.StatusBadGateway, answered(t, call(t.Context(), p)).status)
}
