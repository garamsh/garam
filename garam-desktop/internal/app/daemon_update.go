package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/launched"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/versions"
)

// DaemonChanged is emitted once the daemon was asked to start again,
// for the page to read what the launcher says of it.
const DaemonChanged = "daemon-changed"

const (
	// signInEvery is how often a sign-in that holds the daemon back is
	// read.
	signInEvery = 15 * time.Second
	// daemonSettles is how long the daemon has to come up, or to be gone
	// back from, before the page reads which it was: two starts of 30
	// seconds, each with a pause.
	daemonSettles = 90 * time.Second
)

// DaemonLauncher is the launcher as the daemon's update asks it
// (launched.Run).
type DaemonLauncher interface {
	State(ctx context.Context) (versions.Report, error)
	TurnOnDaemon(ctx context.Context, version string) error
	TryDaemonAgain(ctx context.Context, version string) error
}

// Logins reads the sign-ins to the engines (place.Client).
type Logins interface {
	Login(ctx context.Context, harness string) (place.Login, error)
}

// DaemonUpdate has the daemon follow the app to its version. It is done
// after the app's own change, and at each start of the app, so that a
// change that was cut short is finished (desktop-update.md §The
// button).
type DaemonUpdate struct {
	launcher DaemonLauncher
	runner   Runner
	logins   Logins
	sleep    func(context.Context, time.Duration) error
	changed  func()
}

// NewDaemonUpdate returns the step. changed is called as there may be
// something new to read of the daemon.
func NewDaemonUpdate(launcher DaemonLauncher, runner Runner, logins Logins, sleep func(context.Context, time.Duration) error, changed func()) *DaemonUpdate {
	return &DaemonUpdate{launcher: launcher, runner: runner, logins: logins, sleep: sleep, changed: changed}
}

// Run turns the version that a press gave this app on for the daemon,
// and starts a daemon anew that runs and is not of the version its next
// start would run. The bots' workspaces go on meanwhile.
func (d *DaemonUpdate) Run(ctx context.Context) error {
	report, err := d.launcher.State(ctx)
	if errors.Is(err, launched.ErrNoLauncher) {
		return nil
	}
	if err != nil {
		return err
	}
	if report.Allowed && report.App.On == Version && report.Daemon.On != Version &&
		versions.Compare(Version, report.Package) > 0 && report.Daemon.Offers(Version) {
		if err := d.launcher.TurnOnDaemon(ctx, Version); err != nil {
			return err
		}
	}
	return d.restart(ctx)
}

// TryAgain has the daemon run a version once more that did not start.
func (d *DaemonUpdate) TryAgain(ctx context.Context, version string) error {
	if err := d.launcher.TryDaemonAgain(ctx, version); err != nil {
		return err
	}
	return d.restart(ctx)
}

func (d *DaemonUpdate) restart(ctx context.Context) error {
	for d.signingIn(ctx) {
		if err := d.sleep(ctx, signInEvery); err != nil {
			return err
		}
	}
	report, err := d.launcher.State(ctx)
	// One that no launcher started is not installed, or its package's
	// upgrade starts it anew.
	if err != nil || report.Daemon.Current == "" || report.Daemon.Next == report.Daemon.Current {
		return err
	}
	// One that does not run is started by nobody here: it takes the
	// version when it is.
	if out, err := d.runner.Run(ctx, "systemctl", "--user", "try-restart", "--no-block", daemonUnit); err != nil {
		slog.ErrorContext(ctx, "the daemon does not start anew", "error", err, "said", strings.TrimSpace(string(out)))
		return err
	}
	go func() {
		if d.sleep(ctx, daemonSettles) == nil {
			d.changed()
		}
	}()
	return nil
}

// signingIn says whether a sign-in runs that ends with the daemon. A
// daemon that does not answer runs none.
func (d *DaemonUpdate) signingIn(ctx context.Context) bool {
	runs := func(s v1alpha1.LoginSession) bool {
		switch s.State {
		case v1alpha1.SessionStarting, v1alpha1.SessionWaitingForCode, v1alpha1.SessionVerifying:
			return true
		}
		return false
	}
	for _, engine := range seatEngines {
		login, err := d.logins.Login(ctx, engine)
		if err != nil {
			continue
		}
		if login.Session != nil && runs(*login.Session) {
			return true
		}
		for _, s := range login.BotSessions {
			if runs(s) {
				return true
			}
		}
	}
	return false
}
