package hostworkspace

import (
	"context"
	"io"
	"os"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const (
	// renewalAsks is how long an engine may wait for an answer to what it sent where it renews its login:
	// Claude Code (2.1.354) gives a renewal up after half a minute.
	renewalAsks = 35 * time.Second
	// renewalWrites is how long an engine has to write a login down once its connection ended.
	renewalWrites = 2 * time.Second
	// renewalSettles is how long a login file has to stay as it is to be written whole.
	renewalSettles = 500 * time.Millisecond
	// renewalWait bounds how long a workspace's stop waits for its engine's renewal.
	renewalWait = 40 * time.Second
	renewalPoll = 50 * time.Millisecond
)

// renewals are the connections of a place's engines to where they renew a login on an account's login
// folder. What an engine sends there is not read, so each counts as a renewal until the login file was
// written since, or until it was answered in time.
type renewals struct {
	mu    sync.Mutex
	until map[*renewal]time.Time
}

// renewing says whose renewals an egress proxy's connections are.
type renewing struct {
	in *renewals
	// host is where the engine renews its login, empty for one that renews none on a login folder.
	host string
	// workspace is the workspace it runs in, empty for an engine command of the place.
	workspace v1alpha1.Name
	// file is the login file it writes.
	file string
}

// renewal is one such connection. sent is when the engine last sent something on it, kept under the
// renewals' lock.
type renewal struct {
	renewing
	sent time.Time
}

func (r renewing) begin() *renewal {
	one := &renewal{renewing: r}
	one.asks()

	return one
}

// asks has the engine wait for an answer from now on.
func (r *renewal) asks() {
	r.in.mu.Lock()
	defer r.in.mu.Unlock()
	if r.in.until == nil {
		r.in.until = map[*renewal]time.Time{}
	}
	r.sent = time.Now()
	r.in.until[r] = r.sent.Add(renewalAsks)
}

// ended forgets the connection once what it was answered is written down.
func (r *renewal) ended() {
	r.in.mu.Lock()
	r.in.until[r] = time.Now().Add(renewalWrites)
	r.in.mu.Unlock()
	time.AfterFunc(renewalWrites, r.forget)
}

func (r *renewal) forget() {
	r.in.mu.Lock()
	defer r.in.mu.Unlock()
	delete(r.in.until, r)
}

// sends is w, whose every write the engine waits for an answer of.
func (r *renewal) sends(w io.Writer) io.Writer { return renewalWriter{Writer: w, renewal: r} }

type renewalWriter struct {
	io.Writer
	renewal *renewal
}

func (w renewalWriter) Write(p []byte) (int, error) {
	w.renewal.asks()

	return w.Writer.Write(p)
}

// written reports whether the login file was written since the engine last sent something, and stays.
func (r *renewal) written() bool {
	info, err := os.Lstat(r.file)
	if err != nil {
		return false
	}
	changed := changeTime(info)

	return changed.After(r.sent) && time.Since(changed) >= renewalSettles
}

// under reports whether one may be under way that of takes.
func (r *renewals) under(of func(*renewal) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for one, until := range r.until {
		if of(one) && time.Now().Before(until) && !one.written() {
			return true
		}
	}

	return false
}

// wait returns once none is under way that of takes, or answers why ctx ended first.
func (r *renewals) wait(ctx context.Context, of func(*renewal) bool) error {
	for r.under(of) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(renewalPoll):
		}
	}

	return nil
}

// Renewed returns once no engine of the place may be renewing a login, or ctx ended. An engine that is
// ended while it renews loses the login: its provider has taken the renewal token by then.
func (p *Provider) Renewed(ctx context.Context) {
	_ = p.renewals.wait(ctx, func(*renewal) bool { return true })
}

// renewed is Renewed for the engine of one workspace, for renewalWait at most, and no longer once its run,
// where one is given, is hurried. It answers an error where ctx ended first.
func (p *Provider) renewed(ctx context.Context, name v1alpha1.Name, run *process) error {
	limit, cancel := context.WithTimeout(ctx, renewalWait)
	defer cancel()
	err := p.renewals.wait(limit, func(r *renewal) bool {
		return r.workspace == name && (run == nil || !run.hurried.Load())
	})
	if ctx.Err() == nil {
		return nil
	}

	return err
}
