package hostworkspace

import (
	"context"
	"io"
	"sync"
	"time"
)

const (
	// renewalAsks is how long an engine may wait for an answer to what it sent where it renews its login:
	// Claude Code (2.1.354) gives a renewal up after half a minute.
	renewalAsks = 35 * time.Second
	// renewalWrites is how long an engine has to write a login down once its connection ended.
	renewalWrites = 2 * time.Second
	renewalPoll   = 50 * time.Millisecond
)

// renewals are the connections of a place's engines to where they renew a login on an account's login
// folder. What an engine sends there is not read, so each counts as a renewal until it was answered in time.
type renewals struct {
	mu    sync.Mutex
	until map[*renewal]time.Time
}

// renewal is one such connection.
type renewal struct{ of *renewals }

func (r *renewals) begin() *renewal {
	one := &renewal{of: r}
	one.may(renewalAsks)

	return one
}

// may has the connection count for that long from now on.
func (r *renewal) may(last time.Duration) {
	r.of.mu.Lock()
	defer r.of.mu.Unlock()
	if r.of.until == nil {
		r.of.until = map[*renewal]time.Time{}
	}
	r.of.until[r] = time.Now().Add(last)
}

// sends is w, whose every write the engine waits for an answer of.
func (r *renewal) sends(w io.Writer) io.Writer { return renewalWriter{Writer: w, renewal: r} }

type renewalWriter struct {
	io.Writer
	renewal *renewal
}

func (w renewalWriter) Write(p []byte) (int, error) {
	w.renewal.may(renewalAsks)

	return w.Writer.Write(p)
}

func (r *renewals) under() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for one, until := range r.until {
		if time.Now().Before(until) {
			return true
		}
		delete(r.until, one)
	}

	return false
}

// Renewed returns once no engine of the place may be renewing a login, or ctx ended. An engine that is
// ended while it renews loses the login: its provider has taken the renewal token by then.
func (p *Provider) Renewed(ctx context.Context) {
	for p.renewals.under() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(renewalPoll):
		}
	}
}
