package loginrun

import (
	"bytes"
	"regexp"
	"strings"
	"sync"
	"time"
)

// joined by a hyphen, on a line that is no address.
var userCodeShape = regexp.MustCompile(`(?:^|[^A-Za-z0-9-])([A-Z0-9]{4,6}-[A-Z0-9]{4,8})(?:$|[^A-Za-z0-9-])`)

// signInTimeout bounds how long a sign-in run may take to print its address and code. A person has
// the session's own ten minutes (v1alpha1.CodeWait, LOGIN-8) to type the code: the run's wait is that
// one value, so the engine's wait and the session's expiry cannot drift apart.
const signInTimeout = 60 * time.Second

func orDefault(d, fallback time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return fallback
}

// lineSink reads the output of a sign-in run line by line, keeping the first https address and the
// first code of it, and signals once it has both (LOGIN-5, LOGIN-7): nothing else the run prints is
// kept.
type lineSink struct {
	mu      sync.Mutex
	pending []byte
	url     string
	code    string
	closed  bool
	onBoth  func()
	// addressOnly has onBoth called once the address is seen, for a sign-in that shows no code.
	addressOnly bool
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
	if l.url == "" {
		if address, ok := httpsAddress(links, text); ok {
			l.url = address
		}
	}
	if l.code == "" && !strings.Contains(text, "://") {
		if m := userCodeShape.FindStringSubmatch(text); m != nil {
			l.code = m[1]
		}
	}
	if l.url != "" && (l.code != "" || l.addressOnly) && l.onBoth != nil {
		l.onBoth()
		l.onBoth = nil
	}
}

func (l *lineSink) address() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.url
}

func (l *lineSink) userCode() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.code
}
