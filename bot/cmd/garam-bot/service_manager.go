package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// serviceManager is what started the daemon and waits for word of it, such as systemd for a unit of Type=notify
// (sd_notify(3)). The zero value is none.
type serviceManager struct {
	// socket takes the words, and watchdog is the longest the manager goes without one, 0 for any time.
	socket   string
	watchdog time.Duration
	log      *slog.Logger
}

// newServiceManager reads who waits from the environment, and takes it out: what the daemon starts has nothing
// to tell in its place.
func newServiceManager(log *slog.Logger) serviceManager {
	m := serviceManager{socket: os.Getenv("NOTIFY_SOCKET"), log: log}
	if every, err := strconv.ParseInt(os.Getenv("WATCHDOG_USEC"), 10, 64); err == nil && every > 0 {
		m.watchdog = time.Duration(every) * time.Microsecond
	}
	for _, name := range []string{"NOTIFY_SOCKET", "WATCHDOG_USEC", "WATCHDOG_PID"} {
		_ = os.Unsetenv(name)
	}

	return m
}

// startStep is how long the service manager gives a start from each step it finishes, the unit's TimeoutStartSec=.
const startStep = 30 * time.Second

// progress tells of one more step of the start that is finished, so that a slow start goes on and one that
// hangs in a step is ended.
func (m serviceManager) progress() {
	m.tell("EXTEND_TIMEOUT_USEC=" + strconv.FormatInt(startStep.Microseconds(), 10))
}

// readyPoll is how often a daemon that starts is asked whether it answers.
const readyPoll = 50 * time.Millisecond

// follow tells that the daemon is ready once it answers a request at its own socket that needs the place, and
// from then on, three times in each watchdog, that it still does, until ctx ends.
func (m serviceManager) follow(ctx context.Context, apiSocket string) {
	if m.socket == "" {
		return
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", apiSocket)
	}}}
	word, every := "READY=1", readyPoll
	for {
		if answers(ctx, client) {
			m.tell(word)
			word = "WATCHDOG=1"
			if every = m.watchdog / 3; every == 0 {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// answerWait bounds one request of follow.
const answerWait = 5 * time.Second

func answers(ctx context.Context, client *http.Client) bool {
	ctx, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://daemon"+v1alpha1.Prefix+"/place", nil)
	if err != nil {
		return false
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, res.Body)

	return err == nil && res.StatusCode == http.StatusOK
}

func (m serviceManager) tell(word string) {
	if m.socket == "" {
		return
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: m.socket, Net: "unixgram"})
	if err == nil {
		_, err = conn.Write([]byte(word))
		_ = conn.Close()
	}
	if err != nil {
		m.log.Warn("the service manager cannot be told of the daemon", "word", word, "error", err)
	}
}
