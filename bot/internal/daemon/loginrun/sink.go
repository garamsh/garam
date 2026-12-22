package loginrun

import (
	"bytes"
	"strings"
	"sync"
	"time"
)

// signInTimeout bounds how long a sign-in run may take to print its address. A person has the
// session's own ten minutes (v1alpha1.CodeWait, LOGIN-8) to finish the login: the run's wait is
// that one value, so the engine's wait and the session's expiry cannot drift apart.
const signInTimeout = 60 * time.Second

func orDefault(d, fallback time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return fallback
}

// lineSink reads the output of a sign-in run line by line, keeping the first https address of it,
// and signals once it has one (LOGIN-5, LOGIN-7): nothing else the run prints is kept, and of the
// awaited words only that they were seen.
type lineSink struct {
	mu      sync.Mutex
	pending []byte
	url     string
	closed  bool
	// onAddress is called once, when the address is seen.
	onAddress func()
	// awaited is text whose appearance is remembered; empty awaits none.
	awaited string
	saw     bool
}

func (l *lineSink) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending = append(l.pending, p...)
	for {
		i := bytes.IndexAny(l.pending, "\r\n")
		if i < 0 {
			break
		}
		l.line(string(l.pending[:i]))
		l.pending = l.pending[i+1:]
	}
	if len(l.pending) > 1<<16 {
		l.pending = nil
	}

	return len(p), nil
}

func (l *lineSink) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed && len(l.pending) > 0 {
		l.line(string(l.pending))
	}
	l.closed, l.pending = true, nil
}

func (l *lineSink) line(raw string) {
	links, text := terminalText(raw)
	if l.awaited != "" && strings.Contains(text, l.awaited) {
		l.saw = true
	}
	if l.url != "" {
		return
	}
	if address, ok := httpsAddress(links, text); ok {
		l.url = address
		if l.onAddress != nil {
			l.onAddress()
			l.onAddress = nil
		}
	}
}

func (l *lineSink) sawAwaited() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.saw
}

func (l *lineSink) address() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.url
}
