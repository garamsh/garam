package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shortDir is a folder short enough for a socket's path.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "told")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

// toldTo is the socket of a service manager, and the words that reach it.
func toldTo(t *testing.T) (string, <-chan string) {
	t.Helper()
	path := filepath.Join(shortDir(t), "notify")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	words := make(chan string, 100)
	go func() {
		buf := make([]byte, 100)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				return
			}
			words <- string(buf[:n])
		}
	}()

	return path, words
}

func word(t *testing.T, words <-chan string) string {
	t.Helper()
	select {
	case w := <-words:
		return w
	case <-time.After(5 * time.Second):
		t.Fatal("the service manager is told nothing")
		return ""
	}
}

func TestServiceManager_IsToldOfADaemonThatAnswersAndOfNoneThatHangs(t *testing.T) {
	path, words := toldTo(t)
	t.Setenv("NOTIFY_SOCKET", path)
	t.Setenv("WATCHDOG_USEC", "150000")
	t.Setenv("WATCHDOG_PID", "1")
	m := newServiceManager(slog.New(slog.DiscardHandler))
	for _, name := range []string{"NOTIFY_SOCKET", "WATCHDOG_USEC", "WATCHDOG_PID"} {
		_, there := os.LookupEnv(name)
		assert.False(t, there, "what the daemon starts is given %s", name)
	}

	var status atomic.Int32
	status.Store(http.StatusServiceUnavailable)
	socket := filepath.Join(shortDir(t), "api")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/daemon/v1alpha1/place", r.URL.Path)
		w.WriteHeader(int(status.Load()))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go m.follow(ctx, socket)

	time.Sleep(4 * readyPoll)
	require.Empty(t, words, "one that does not answer is not ready")
	status.Store(http.StatusOK)
	assert.Equal(t, "READY=1", word(t, words))
	assert.Equal(t, "WATCHDOG=1", word(t, words))
	assert.Equal(t, "WATCHDOG=1", word(t, words))
	status.Store(http.StatusServiceUnavailable)
	time.Sleep(100 * time.Millisecond)
	for len(words) > 0 {
		<-words
	}
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, words, "one that hangs says nothing")
}

func TestRunDaemon_TellsTheServiceManagerThatItIsReadyAndThatItStops(t *testing.T) {
	path, words := toldTo(t)
	t.Setenv("NOTIFY_SOCKET", path)
	root := shortDir(t)
	t.Setenv("HOME", filepath.Join(root, "home"))
	cfg := aPersonsOwnService()
	serveIn(t, root, &cfg)
	cfg.sandbox.off = true
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- runDaemon(ctx, cfg) }()
	steps, next := 0, word(t, words)
	for ; next == "EXTEND_TIMEOUT_USEC=30000000"; next = word(t, words) {
		steps++
	}
	assert.Equal(t, 4, steps, "each step of the start that is finished gives it more time")
	assert.Equal(t, "READY=1", next)
	cancel()
	assert.Equal(t, "STOPPING=1", word(t, words))
	<-ended
}
