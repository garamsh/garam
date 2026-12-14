package app_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

type fakeRunner struct {
	output []byte
	err    error
	ran    []string
	input  string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.ran = append([]string{name}, args...)
	return f.output, f.err
}

func (f *fakeRunner) RunInput(ctx context.Context, input []byte, name string, args ...string) ([]byte, error) {
	f.input = string(input)
	return f.Run(ctx, name, args...)
}

type exitCode int

func (e exitCode) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exitCode) ExitCode() int { return int(e) }

func TestStartDaemon_AsksPkexecForTheUnit(t *testing.T) {
	runner := &fakeRunner{}

	got := app.NewDaemonService(runner, nil).Start(t.Context())

	assert.Equal(t, app.DaemonStart{Outcome: app.Started}, got)
	assert.Equal(t, []string{"pkexec", "systemctl", "start", "garam-bot-daemon.service"}, runner.ran)
}

func TestStartDaemon_SaysWhyNothingStarted(t *testing.T) {
	for name, c := range map[string]struct {
		output string
		err    error
		want   app.DaemonStart
	}{
		"no pkexec":      {err: &exec.Error{Name: "pkexec", Err: exec.ErrNotFound}, want: app.DaemonStart{Outcome: app.NoPkexec}},
		"dismissed":      {err: exitCode(126), want: app.DaemonStart{Outcome: app.Refused}},
		"not authorized": {err: exitCode(127), want: app.DaemonStart{Outcome: app.Refused}},
		"unit missing": {output: "Unit not found.\n", err: exitCode(5),
			want: app.DaemonStart{Outcome: app.StartFailed, Detail: "Unit not found."}},
		"no output": {err: errors.New("killed"), want: app.DaemonStart{Outcome: app.StartFailed, Detail: "killed"}},
	} {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{output: []byte(c.output), err: c.err}

			assert.Equal(t, c.want, app.NewDaemonService(runner, nil).Start(t.Context()))
		})
	}
}

func TestAdmit_AsksPkexecForThisAccount(t *testing.T) {
	runner := &fakeRunner{}

	got := app.NewDaemonService(runner, nil).Admit(t.Context())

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

			assert.Equal(t, c.want, app.NewDaemonService(runner, nil).Admit(t.Context()))
		})
	}
}

func TestSetDeveloperMode_AsksPkexecForTheDaemonsOwnCommand(t *testing.T) {
	for on, state := range map[bool]string{true: "on", false: "off"} {
		runner := &fakeRunner{}

		got := app.NewDaemonService(runner, nil).SetDeveloperMode(t.Context(), on)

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
			assert.Equal(t, c.want, app.NewDaemonService(runner, nil).SetDeveloperMode(t.Context(), true))
		})
	}
}
