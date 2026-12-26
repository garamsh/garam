package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/launched"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/versions"
)

// daemonPC is a PC whose launcher, unit and sign-ins write down in did
// what they are asked.
type daemonPC struct {
	report versions.Report
	err    error
	did    []string
	// signIns are the states of the sign-ins that each read finds.
	signIns []string
}

func (p *daemonPC) State(context.Context) (versions.Report, error) { return p.report, p.err }

func (p *daemonPC) TurnOnDaemon(_ context.Context, version string) error {
	p.did = append(p.did, "turns on "+version)
	p.report.Daemon.On, p.report.Daemon.Next = version, version
	return nil
}

func (p *daemonPC) TryDaemonAgain(_ context.Context, version string) error {
	p.did = append(p.did, "forgets "+version)
	p.report.Daemon.Next = version
	return nil
}

func (p *daemonPC) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	p.did = append(p.did, args[1])
	return nil, nil
}

func (p *daemonPC) Login(_ context.Context, engine string) (place.Login, error) {
	if engine != place.ClaudeCode || len(p.signIns) == 0 {
		return place.Login{}, place.ErrNoLogin
	}
	state := p.signIns[0]
	p.signIns = p.signIns[1:]
	return place.Login{Session: &v1alpha1.LoginSession{State: state}, BotSessions: []v1alpha1.LoginSession{{State: v1alpha1.SessionSucceeded}}}, nil
}

func (p *daemonPC) update(t *testing.T) *app.DaemonUpdate {
	t.Helper()
	was := app.Version
	app.Version = "1.1.0"
	t.Cleanup(func() { app.Version = was })
	return app.NewDaemonUpdate(p, p, p, func(_ context.Context, d time.Duration) error {
		if d < time.Minute {
			p.did = append(p.did, "waits")
			return nil
		}
		return context.Canceled
	}, func() {})
}

func TestDaemonUpdate_FollowsTheAppAndFinishesWhatWasCutShort(t *testing.T) {
	pressed := versions.PartReport{On: "1.1.0", Current: "1.1.0", Next: "1.1.0"}
	for name, tt := range map[string]struct {
		report versions.Report
		want   []string
	}{
		"a press gave the app its version": {
			versions.Report{Allowed: true, Package: "1.0.0", App: pressed, Daemon: versions.PartReport{Current: "1.0.0", Next: "1.0.0"}},
			[]string{"turns on 1.1.0", "try-restart"},
		},
		"the PC went off before the daemon started again": {
			versions.Report{Allowed: true, Package: "1.0.0", App: pressed, Daemon: versions.PartReport{On: "1.1.0", Current: "1.0.0", Next: "1.1.0"}},
			[]string{"try-restart"},
		},
		"it is done": {
			versions.Report{Allowed: true, Package: "1.0.0", App: pressed, Daemon: versions.PartReport{On: "1.1.0", Current: "1.1.0", Next: "1.1.0"}}, nil,
		},
		"the daemon went back from it": {
			versions.Report{Allowed: true, Package: "1.0.0", App: pressed,
				Daemon: versions.PartReport{On: "1.0.5", Current: "1.0.0", Next: "1.0.0", Refused: []string{"1.1.0"}}}, nil,
		},
		"the package brought the app its version": {
			versions.Report{Allowed: true, Package: "1.1.0", Daemon: versions.PartReport{Current: "1.0.0", Next: "1.1.0"}},
			[]string{"try-restart"},
		},
		"the daemon never ran": {
			versions.Report{Allowed: true, Package: "1.0.0", App: pressed, Daemon: versions.PartReport{Next: "1.0.0"}},
			[]string{"turns on 1.1.0"},
		},
		"an administrator turned updates off": {
			versions.Report{Package: "1.0.0", App: pressed, Daemon: versions.PartReport{Current: "1.0.0", Next: "1.0.0"}}, nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := &daemonPC{report: tt.report}
			require.NoError(t, p.update(t).Run(t.Context()))
			assert.Equal(t, tt.want, p.did)
		})
	}
}

func TestDaemonUpdate_WaitsForASignInToEnd(t *testing.T) {
	p := &daemonPC{
		report:  versions.Report{Daemon: versions.PartReport{Current: "1.0.0", Next: "1.1.0"}},
		signIns: []string{v1alpha1.SessionWaitingForCode, v1alpha1.SessionVerifying, v1alpha1.SessionSucceeded},
	}
	require.NoError(t, p.update(t).Run(t.Context()))
	assert.Equal(t, []string{"waits", "waits", "try-restart"}, p.did)
}

func TestDaemonUpdate_AnAppWithNoLauncherChangesNothing(t *testing.T) {
	p := &daemonPC{err: launched.ErrNoLauncher}
	require.NoError(t, p.update(t).Run(t.Context()))
	assert.Empty(t, p.did)

	p = &daemonPC{err: errors.New("broken")}
	require.Error(t, p.update(t).Run(t.Context()))
	assert.Empty(t, p.did)
}

func TestUpdateService_SaysThatTheDaemonWentBackAndTriesAgain(t *testing.T) {
	p := &daemonPC{report: versions.Report{Daemon: versions.PartReport{Current: "1.0.0", Next: "1.0.0", Undone: "1.1.0"}}}
	s := service(t, &launcher{report: p.report}, &brings{}, app.WithDaemon(p.update(t)))
	from, err := s.DaemonWentBackFrom(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "1.1.0", from)

	require.NoError(t, s.TryDaemonAgain(t.Context(), from))
	assert.Equal(t, []string{"forgets 1.1.0", "try-restart"}, p.did)
	require.Error(t, service(t, &launcher{}, &brings{}).TryDaemonAgain(t.Context(), from))
}
