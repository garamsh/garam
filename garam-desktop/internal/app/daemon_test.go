package app_test

import (
	"context"
	"errors"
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
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.ran = append([]string{name}, args...)
	return f.output, f.err
}

type exitCode int

func (e exitCode) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exitCode) ExitCode() int { return int(e) }

func TestStartDaemon_AsksPkexecForTheUnit(t *testing.T) {
	runner := &fakeRunner{}

	got := app.NewDaemonService(runner).Start(t.Context())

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

			assert.Equal(t, c.want, app.NewDaemonService(runner).Start(t.Context()))
		})
	}
}
