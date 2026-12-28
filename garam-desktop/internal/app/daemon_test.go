package app_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

type fakeRunner struct {
	output []byte
	err    error
	ran    []string
	// all is every run, in order.
	all [][]string
	// errs, where set, answers each run by its program in place of err.
	errs map[string]error
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.ran = append([]string{name}, args...)
	f.all = append(f.all, f.ran)
	if err, ok := f.errs[name]; ok {
		return f.output, err
	}
	return f.output, f.err
}

type exitCode int

func (e exitCode) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exitCode) ExitCode() int { return int(e) }

var startUnit = []string{"systemctl", "--user", "enable", "--now", "garam-bot-daemon.service"}

// folders are a person's state folder, not made, and a system service's
// state folder holding one file.
func folders(t *testing.T) app.DaemonFolders {
	t.Helper()
	dir := t.TempDir()
	system := filepath.Join(dir, "var", "lib", "garam-bot-daemon")
	require.NoError(t, os.MkdirAll(system, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(system, "state.json"), []byte("{}"), 0o600))
	return app.DaemonFolders{State: filepath.Join(dir, "home", ".local", "state", "garam-bot"), SystemState: system}
}

func TestStartDaemon_StartsThePersonsOwnUnitWithNoPassword(t *testing.T) {
	runner := &fakeRunner{}

	got := app.NewDaemonService(runner, app.DaemonFolders{}, nil).Start(t.Context())

	assert.Equal(t, app.DaemonStart{Outcome: app.Started}, got)
	assert.Equal(t, [][]string{startUnit}, runner.all)
}

func TestStartDaemon_SaysWhyNothingStarted(t *testing.T) {
	for name, c := range map[string]struct {
		output string
		err    error
		want   app.DaemonStart
	}{
		"unit missing": {output: "Failed to enable unit: Unit file garam-bot-daemon.service does not exist.\n", err: exitCode(1),
			want: app.DaemonStart{Outcome: app.StartFailed, Detail: "Failed to enable unit: Unit file garam-bot-daemon.service does not exist."}},
		"no output": {err: errors.New("killed"), want: app.DaemonStart{Outcome: app.StartFailed, Detail: "killed"}},
	} {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{output: []byte(c.output), err: c.err}

			assert.Equal(t, c.want, app.NewDaemonService(runner, app.DaemonFolders{}, nil).Start(t.Context()))
		})
	}
}

func TestStartDaemon_MovesNothingAndStartsNothingWithoutTheirAnswer(t *testing.T) {
	runner := &fakeRunner{}
	f := folders(t)

	got := app.NewDaemonService(runner, f, nil).Start(t.Context())

	assert.Equal(t, app.DaemonStart{Outcome: app.SystemStateFound}, got)
	assert.Empty(t, runner.all, "nothing is run, pkexec least of all")
	assert.NoDirExists(t, f.State, "the person's state folder is not made")
	assert.FileExists(t, filepath.Join(f.SystemState, "state.json"), "the old state is left as it is")
}

func TestStartDaemon_StartsWhereThePersonsStateHoldsAnything(t *testing.T) {
	runner := &fakeRunner{}
	f := folders(t)
	require.NoError(t, os.MkdirAll(f.State, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(f.State, "state.json"), []byte("{}"), 0o600))

	assert.Equal(t, app.DaemonStart{Outcome: app.Started}, app.NewDaemonService(runner, f, nil).Start(t.Context()))
	assert.Equal(t, [][]string{startUnit}, runner.all)

	runner = &fakeRunner{}
	f.SystemState = filepath.Join(t.TempDir(), "none")
	require.NoError(t, os.Remove(filepath.Join(f.State, "state.json")))
	assert.Equal(t, app.DaemonStart{Outcome: app.Started}, app.NewDaemonService(runner, f, nil).Start(t.Context()),
		"with no system service's state there is nothing to ask")
}

func TestMoveSystemState_StopsCopiesThroughPkexecAndStarts(t *testing.T) {
	runner := &fakeRunner{}
	f := folders(t)

	got := app.NewDaemonService(runner, f, nil).MoveSystemState(t.Context())

	assert.Equal(t, app.DaemonStart{Outcome: app.Started}, got)
	assert.Equal(t, [][]string{
		{"systemctl", "--user", "stop", "garam-bot-daemon.service"},
		{"pkexec", "garam-bot", "system-state", "move", f.State},
		startUnit,
	}, runner.all)
	info, err := os.Stat(f.State)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), "the folder the move fills is the person's alone")
}

func TestMoveSystemState_StartsNothingWhereTheMoveWasNotMade(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want app.DaemonStart
	}{
		"no pkexec": {err: &exec.Error{Name: "pkexec", Err: exec.ErrNotFound}, want: app.DaemonStart{Outcome: app.NoPkexec}},
		"dismissed": {err: exitCode(126), want: app.DaemonStart{Outcome: app.Refused}},
		"refused":   {err: exitCode(1), want: app.DaemonStart{Outcome: app.StartFailed, Detail: "exit status 1"}},
	} {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{errs: map[string]error{"pkexec": c.err}}

			assert.Equal(t, c.want, app.NewDaemonService(runner, folders(t), nil).MoveSystemState(t.Context()))
			assert.NotContains(t, runner.all, startUnit)
		})
	}
}

func TestStartLeavingSystemState_StartsAndIsNotAskedAgain(t *testing.T) {
	runner := &fakeRunner{}
	f := folders(t)
	service := app.NewDaemonService(runner, f, nil)

	assert.Equal(t, app.DaemonStart{Outcome: app.Started}, service.StartLeavingSystemState(t.Context()))
	assert.Equal(t, [][]string{startUnit}, runner.all)
	assert.FileExists(t, filepath.Join(f.SystemState, "state.json"), "the old state is left as it is")
	assert.Equal(t, app.DaemonStart{Outcome: app.Started}, service.Start(t.Context()), "the move is not offered again")
	assert.Equal(t, app.DaemonStart{Outcome: app.StartFailed, Detail: "there is no earlier system service's state to move into an empty state folder"},
		service.MoveSystemState(t.Context()))
}

func TestUserDaemonFolders_AreTheUnitsStateFolder(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/home/ada/.state")
	assert.Equal(t, app.DaemonFolders{State: "/home/ada/.state/garam-bot", SystemState: "/var/lib/garam-bot-daemon"}, app.UserDaemonFolders())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	assert.Equal(t, filepath.Join(home, ".local", "state", "garam-bot"), app.UserDaemonFolders().State)
}

func TestAdmit_AsksPkexecForThisAccount(t *testing.T) {
	runner := &fakeRunner{}

	got := app.NewDaemonService(runner, app.DaemonFolders{}, nil).Admit(t.Context())

	assert.Equal(t, app.DaemonAdmit{Outcome: app.Admitted}, got)
	assert.Equal(t, []string{"pkexec", "garam-bot", "admit", strconv.Itoa(os.Getuid())}, runner.ran)
}

func TestAdmit_SaysWhyTheAccountWasNotAllowed(t *testing.T) {
	for name, c := range map[string]struct {
		output string
		err    error
		want   app.DaemonAdmit
	}{
		"no pkexec":      {err: &exec.Error{Name: "pkexec", Err: exec.ErrNotFound}, want: app.DaemonAdmit{Outcome: app.AdmitNoPkexec}},
		"dismissed":      {err: exitCode(126), want: app.DaemonAdmit{Outcome: app.AdmitRefused}},
		"not authorized": {err: exitCode(127), want: app.DaemonAdmit{Outcome: app.AdmitRefused}},
		"command missing": {output: "garam-bot: unknown command \"admit\"\n", err: exitCode(1),
			want: app.DaemonAdmit{Outcome: app.AdmitFailed, Detail: "garam-bot: unknown command \"admit\""}},
		"no output": {err: errors.New("killed"), want: app.DaemonAdmit{Outcome: app.AdmitFailed, Detail: "killed"}},
	} {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{output: []byte(c.output), err: c.err}

			assert.Equal(t, c.want, app.NewDaemonService(runner, app.DaemonFolders{}, nil).Admit(t.Context()))
		})
	}
}

func TestSetDeveloperMode_AsksPkexecForTheDaemonsOwnCommand(t *testing.T) {
	for on, state := range map[bool]string{true: "on", false: "off"} {
		runner := &fakeRunner{}

		got := app.NewDaemonService(runner, app.DaemonFolders{}, nil).SetDeveloperMode(t.Context(), on)

		assert.Equal(t, app.DaemonDeveloperMode{Outcome: app.DeveloperChanged}, got)
		assert.Equal(t, []string{"pkexec", "garam-bot", "developer-mode", state}, runner.ran)
	}
}

func TestSetDeveloperMode_SaysWhyItWasNotChanged(t *testing.T) {
	for name, c := range map[string]struct {
		output []byte
		err    error
		want   app.DaemonDeveloperMode
	}{
		"no pkexec":      {err: &exec.Error{Name: "pkexec", Err: exec.ErrNotFound}, want: app.DaemonDeveloperMode{Outcome: app.DeveloperNoPkexec}},
		"dismissed":      {err: exitCode(126), want: app.DaemonDeveloperMode{Outcome: app.DeveloperRefused}},
		"not authorized": {err: exitCode(127), want: app.DaemonDeveloperMode{Outcome: app.DeveloperRefused}},
		"failed": {output: []byte("restart garam-bot-daemon.service: exit status 5\n"), err: exitCode(1),
			want: app.DaemonDeveloperMode{Outcome: app.DeveloperFailed, Detail: "restart garam-bot-daemon.service: exit status 5"}},
	} {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{output: c.output, err: c.err}
			assert.Equal(t, c.want, app.NewDaemonService(runner, app.DaemonFolders{}, nil).SetDeveloperMode(t.Context(), true))
		})
	}
}

// sandboxes counts the times it was asked to keep the seats' bots in a
// sandbox, which err refuses.
type sandboxes struct {
	err   error
	asked int
}

func (s *sandboxes) SandboxRegistered(context.Context) error {
	s.asked++
	return s.err
}

func TestSetDeveloperMode_KeepsTheSeatsBotsSandboxedFirst(t *testing.T) {
	for name, c := range map[string]struct {
		on    bool
		err   error
		ran   bool
		asked int
	}{
		"turned on":          {on: true, ran: true, asked: 1},
		"turned off":         {ran: true},
		"one cannot be kept": {on: true, err: errors.New("the daemon did not answer"), asked: 1},
	} {
		t.Run(name, func(t *testing.T) {
			runner, seats := &fakeRunner{}, &sandboxes{err: c.err}

			app.NewDaemonService(runner, app.DaemonFolders{}, seats).SetDeveloperMode(t.Context(), c.on)

			assert.Equal(t, c.ran, runner.ran != nil)
			assert.Equal(t, c.asked, seats.asked)
		})
	}
}

// unitShown is what `systemctl show` prints of a unit that was enabled and
// never started, with each of over in place of its line.
func unitShown(over ...string) []byte {
	lines := []string{
		"LoadState=loaded", "UnitFileState=enabled", "ActiveState=inactive",
		"ActiveEnterTimestamp=", "InactiveExitTimestamp=",
	}
	for _, one := range over {
		name, _, _ := strings.Cut(one, "=")
		for i, line := range lines {
			if strings.HasPrefix(line, name+"=") {
				lines[i] = one
			}
		}
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

var showUnit = []string{
	"systemctl", "--user", "show", "--property=ActiveEnterTimestamp", "--property=ActiveState",
	"--property=InactiveExitTimestamp", "--property=LoadState", "--property=UnitFileState",
	"garam-bot-daemon.service",
}

func TestStartUnrunDaemon_StartsAnEnabledUnitNothingHasStarted(t *testing.T) {
	runner := &fakeRunner{output: unitShown()}

	app.StartUnrunDaemon(t.Context(), app.NewDaemonService(runner, app.DaemonFolders{}, nil))

	assert.Equal(t, [][]string{showUnit, startUnit}, runner.all)
}

func TestStartUnrunDaemon_LeavesEveryOtherUnitAlone(t *testing.T) {
	const then = "Mon 2026-12-28 09:00:00 KST"
	cases := map[string]*fakeRunner{
		"one the person stopped": {output: unitShown("ActiveEnterTimestamp="+then, "InactiveExitTimestamp="+then)},
		"a running one":          {output: unitShown("ActiveState=active", "ActiveEnterTimestamp="+then, "InactiveExitTimestamp="+then)},
		"a disabled one":         {output: unitShown("UnitFileState=disabled")},
		"a masked one":           {output: unitShown("LoadState=masked", "UnitFileState=masked")},
		"one whose start failed": {output: unitShown("ActiveState=failed", "InactiveExitTimestamp="+then)},
		"a failed start reset":   {output: unitShown("InactiveExitTimestamp=" + then)},
		"one that is starting":   {output: unitShown("ActiveState=activating", "InactiveExitTimestamp="+then)},
		"one that did not load":  {output: unitShown("LoadState=error")},
		"failed, with no times":  {output: unitShown("ActiveState=failed")},
		"one that ran before":    {output: unitShown("ActiveEnterTimestamp=" + then)},
		"no unit installed":      {output: unitShown("LoadState=not-found", "UnitFileState=")},
		"an answer of nothing":   {},
		"no bus to ask":          {output: unitShown(), err: errors.New("Failed to connect to bus")},
	}
	for name, runner := range cases {
		t.Run(name, func(t *testing.T) {
			app.StartUnrunDaemon(t.Context(), app.NewDaemonService(runner, app.DaemonFolders{}, nil))

			assert.Equal(t, [][]string{showUnit}, runner.all, "it is asked after and nothing is started")
		})
	}
}

func TestStartUnrunDaemon_AsksBeforeMovingAnEarlierSystemServicesState(t *testing.T) {
	runner := &fakeRunner{output: unitShown()}

	app.StartUnrunDaemon(t.Context(), app.NewDaemonService(runner, folders(t), nil))

	assert.Equal(t, [][]string{showUnit}, runner.all)
}
