package hostworkspace

import (
	"context"
	"io"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/loginrenewal"
)

const (
	// renewalWrites is how long an engine has to write a login down once its connection ended.
	renewalWrites = 2 * time.Second
	// renewalSettles is how long a login file has to stay as it is to be written whole.
	renewalSettles = 500 * time.Millisecond
	// renewalWait bounds how long the end of a workspace waits for its engine's renewal, from when it was
	// first asked for: a Bot that keeps connecting there holds its end no longer.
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
	// lock, where not empty, is the folder it holds as a lock while it renews its login, for a host it reaches
	// for its work too: no connection there is a renewal without it.
	lock string
	// within is how long it may wait for an answer there (AccountLogin.RenewsWithin).
	within time.Duration
}

// renewal is one such connection. sent is when the engine last sent something on it, kept under the
// renewals' lock.
type renewal struct {
	renewing
	sent time.Time
}

// answer is what the workspace's adapter is told where it asks whether its engine renews its login.
func (r renewing) answer() int {
	if r.in.under(func(one *renewal) bool { return one.workspace == r.workspace }) {
		return loginrenewal.Renewing
	}

	return loginrenewal.Settled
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
	r.in.until[r] = r.sent.Add(r.within)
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

// written reports whether the login file was written since the engine last sent something, and stays. It may
// be another workspace's engine that wrote it: they renew one at a time under a lock of the login folder.
func (r *renewal) written() bool {
	info, err := os.Lstat(r.file)
	if err != nil {
		return false
	}
	changed := changeTime(info)

	return changed.After(r.sent) && time.Since(changed) >= renewalSettles
}

// locked reports whether the engine holds the lock of a renewal, or takes none.
func (r *renewal) locked() bool {
	if r.lock == "" {
		return true
	}
	_, err := os.Lstat(r.lock)

	return err == nil
}

// under reports whether one may be under way that of takes.
func (r *renewals) under(of func(*renewal) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for one, until := range r.until {
		if of(one) && time.Now().Before(until) && one.locked() && !one.written() {
			return true
		}
	}

	return false
}

// wait returns once none is under way that of takes, or answers why ctx ended first.
func (r *renewals) wait(ctx context.Context, of func(*renewal) bool) error {
	return settled(ctx, func() bool { return !r.under(of) })
}

// settled returns once is answers true, or answers why ctx ended first.
func settled(ctx context.Context, is func() bool) error {
	for !is() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(renewalPoll):
		}
	}

	return nil
}

// Renewed returns once no engine that ends with this process may be renewing a login, or ctx ended. An engine
// that is ended while it renews loses the login: its provider has taken the renewal token by then.
func (p *Provider) Renewed(ctx context.Context) {
	if p.renewals.wait(ctx, func(*renewal) bool { return true }) != nil {
		return
	}
	if p.staysOn() {
		return
	}
	p.mu.Lock()
	runs := slices.Collect(maps.Values(p.live))
	p.mu.Unlock()
	for _, run := range runs {
		if settled(ctx, func() bool { return !run.renewing(ctx) }) != nil {
			return
		}
	}
}

// renewed returns once the engine of the workspace's run may not be renewing its login, or is to end though
// it may: once the run is hurried, or renewalWait after its end was first asked for (process.ends). It
// answers an error where ctx ended first.
func (p *Provider) renewed(ctx context.Context, run *process) error {
	return settled(ctx, func() bool {
		return run.hurried.Load() || time.Since(run.asked) >= p.renewalWait || !run.renewing(ctx)
	})
}

// renewing reports whether the run's engine may be renewing its login.
func (pr *process) renewing(ctx context.Context) bool {
	return pr.runner != nil && pr.alive() && pr.runner.renewing(ctx) && pr.alive()
}
