// Package launched is the app's side of the launcher that started it
// (ADR-0395): the marks the app leaves of its run, by which the launcher
// tells whether a version starts and goes on. garam-launch's contract.go
// is the other side.
package launched

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// prefix begins the variables the launcher sets.
const prefix = "GARAM_LAUNCH_"

// Run is one run of the app. One that no launcher started leaves no
// marks and is ready from its beginning.
type Run struct {
	dir, tool string
	// onTrial says that the version has trial to run on yet.
	onTrial bool
	trial   time.Duration
	// fresh says that the version was never ready before this run, so
	// that going back from it puts the data back as it was.
	fresh bool
	began time.Time
	joins bool

	mu    sync.Mutex
	shown bool
	ready chan struct{}
}

// FromEnvironment reads what the launcher says, and takes it out of the
// environment: what the app starts was started by no launcher.
func FromEnvironment() *Run {
	given := map[string]string{}
	for _, v := range os.Environ() {
		if name, value, _ := strings.Cut(v, "="); strings.HasPrefix(name, prefix) {
			given[strings.TrimPrefix(name, prefix)] = value
			_ = os.Unsetenv(name)
		}
	}
	r := &Run{dir: given["RUN"], tool: given["TOOL"], began: time.Now(), ready: make(chan struct{}), joins: given["JOINS"] != ""}
	if left, err := strconv.Atoi(given["TRIAL"]); err == nil && r.dir != "" {
		r.onTrial, r.trial, r.fresh = true, time.Duration(left)*time.Second, given["WAS_READY"] == ""
	}
	if !r.fresh {
		close(r.ready)
	}
	return r
}

// Tool is the launcher, and "" where none started this app.
func (r *Run) Tool() string { return r.tool }

// Joins says that another app runs, whose data this one leaves alone. It
// hands over to that one and ends.
func (r *Run) Joins() bool { return r.joins }

// Ready is closed once the app may begin what it does by itself. Before
// a version's first ready mark it only brings the data to its own form,
// since going back would lose anything else it wrote.
func (r *Run) Ready() <-chan struct{} { return r.ready }

// Shown says that the page is on the screen, which is what the app is
// ready by. A version that has passed its remaining time from then on
// has passed its trial.
func (r *Run) Shown() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dir == "" || r.shown {
		return
	}
	if err := r.mark("ready", ""); err != nil {
		// Unmarked, a version never ready before does not begin. The next
		// time the page is shown it tries again.
		slog.Error("the launcher is not told that the app is ready", "error", err)
		return
	}
	r.shown = true
	if r.fresh {
		close(r.ready)
	}
	if r.onTrial {
		time.AfterFunc(r.trial-time.Since(r.began), r.pass)
	}
}

func (r *Run) pass() {
	if err := r.mark("passed", ""); err != nil {
		slog.Error("the launcher is not told that this version passed its trial", "error", err)
		return
	}
	if out, err := exec.CommandContext(context.Background(), r.tool, "settle").CombinedOutput(); err != nil { //nolint:gosec // the launcher names itself
		slog.Warn("the launcher does not tidy up after the trial; it does at the next start", "error", err, "said", string(out))
	}
}

// Ends says that the app was told to end: by the person, a signal or the
// PC. Whatever becomes of it after that is no failure of its version.
func (r *Run) Ends() {
	if r.dir == "" {
		return
	}
	if err := r.mark("ended", strconv.Itoa(int(time.Since(r.began).Seconds()))); err != nil {
		slog.Error("the launcher is not told that the app was asked to end", "error", err)
	}
}

// GoesOn takes back that the app ends.
func (r *Run) GoesOn() {
	if r.dir == "" {
		return
	}
	if err := os.Remove(filepath.Join(r.dir, "ended")); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Error("the launcher goes on taking the app for one asked to end", "error", err)
	}
}

// ErrNoLauncher is an app that no launcher started, whose versions are
// whatever installed it.
var ErrNoLauncher = errorx.New(errorx.KindFailedPrecondition, "no launcher started this app")

// ErrLauncher is a launcher that did not do what it was asked to. Why
// is in the log.
var ErrLauncher = errorx.NewWithCode(errorx.KindUnavailable, "update.launcher", "the launcher did not do it", nil)

// State asks the launcher what an update of this app goes by.
func (r *Run) State(ctx context.Context) (versions.Report, error) {
	var report versions.Report
	out, err := r.call(ctx, "state")
	if err != nil {
		return report, err
	}
	if err := json.Unmarshal(out, &report); err != nil {
		slog.ErrorContext(ctx, "the launcher's state cannot be read", "error", err)
		return versions.Report{}, ErrLauncher
	}
	return report, nil
}

// TurnOn has the launcher run a version of the app from its next start
// on.
func (r *Run) TurnOn(ctx context.Context, version string) error {
	_, err := r.call(ctx, "turn-on", versions.App, version)
	return err
}

// TryAgain has the launcher forget that a version of the app was
// undone, so that the app's next start picks it as before.
func (r *Run) TryAgain(ctx context.Context, version string) error {
	_, err := r.call(ctx, "try-again", versions.App, version)
	return err
}

// TurnOnDaemon is TurnOn for the daemon.
func (r *Run) TurnOnDaemon(ctx context.Context, version string) error {
	_, err := r.call(ctx, "turn-on", versions.Daemon, version)
	return err
}

// TryDaemonAgain is TryAgain for the daemon.
func (r *Run) TryDaemonAgain(ctx context.Context, version string) error {
	_, err := r.call(ctx, "try-again", versions.Daemon, version)
	return err
}

// Brought tells the launcher that a version lies whole on this PC, so
// that it takes the downloads before it away.
func (r *Run) Brought(ctx context.Context, version string) error {
	_, err := r.call(ctx, "brought", version)
	return err
}

func (r *Run) call(ctx context.Context, args ...string) ([]byte, error) {
	if r.tool == "" {
		return nil, ErrNoLauncher
	}
	out, err := exec.CommandContext(ctx, r.tool, args...).Output() //nolint:gosec // the launcher names itself
	if err == nil {
		return out, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	said := ""
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		said = strings.TrimSpace(string(exit.Stderr))
	}
	slog.ErrorContext(ctx, "the launcher did not do what it was asked to", "asked", args, "error", err, "said", said)
	return nil, ErrLauncher
}

// mark leaves the mark name, on the disk before it returns.
func (r *Run) mark(name, content string) error {
	f, err := os.OpenFile(filepath.Join(r.dir, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	dir, err := os.Open(r.dir)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

// login1 is the system's session manager, which tells every program that
// the PC goes off before it takes the screen from any.
const (
	login1Name      = "org.freedesktop.login1"
	login1Path      = "/org/freedesktop/login1"
	login1Manager   = "org.freedesktop.login1.Manager"
	preparesForShut = "PrepareForShutdown"
)

// FollowShutdown marks the end as the PC goes off or restarts, until ctx
// ends. A desktop then closes the app's screen, on which it exits with
// an error and no word from the person.
func (r *Run) FollowShutdown(ctx context.Context, connect func(...dbus.ConnOption) (*dbus.Conn, error)) error {
	if r.dir == "" {
		return nil
	}
	conn, err := connect()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if err := conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(login1Name), dbus.WithMatchObjectPath(login1Path), dbus.WithMatchInterface(login1Manager), dbus.WithMatchMember(preparesForShut)); err != nil {
		return err
	}
	signals := make(chan *dbus.Signal, 4)
	conn.Signal(signals)
	for {
		select {
		case <-ctx.Done():
			return nil
		case s, ok := <-signals:
			if !ok {
				return errors.New("the system bus closed the connection")
			}
			if s.Path != login1Path || s.Name != login1Manager+"."+preparesForShut || len(s.Body) != 1 {
				continue
			}
			if off, _ := s.Body[0].(bool); off {
				r.Ends()
			} else {
				r.GoesOn()
			}
		}
	}
}
