package app

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// daemonUnit is the daemon's system unit, as garam-bot's packages
// install it (garam-bot docs/operations/daemon-linux.md).
const daemonUnit = "garam-bot-daemon.service"

// pkexec's exit codes for a dialog the person dismissed and for an
// authorization it could not obtain (pkexec(1)).
const (
	pkexecDismissed     = 126
	pkexecNotAuthorized = 127
)

// Runner runs a program and answers its combined output.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// ExecRunner is the Runner of the system's programs.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// StartOutcome says what asking for the daemon's start came to.
type StartOutcome string

// The outcomes of a start.
const (
	Started StartOutcome = "started"
	// NoPkexec is a PC without pkexec, so nothing was asked.
	NoPkexec StartOutcome = "noPkexec"
	// Refused is a password not given or not accepted.
	Refused StartOutcome = "refused"
	// StartFailed is a start that was allowed and did not work.
	StartFailed StartOutcome = "failed"
)

// DaemonStart is the answer of a start.
type DaemonStart struct {
	Outcome StartOutcome `json:"outcome"`
	// Detail is what the programs said, where Outcome is failed.
	Detail string `json:"detail"`
}

// DaemonService starts the PC's daemon, which its client cannot reach
// while it is down.
type DaemonService struct {
	runner Runner
}

// NewDaemonService returns the service over runner.
func NewDaemonService(runner Runner) *DaemonService {
	return &DaemonService{runner: runner}
}

// Start asks the system to start the daemon's unit, through pkexec,
// which asks the person for their password.
func (s *DaemonService) Start(ctx context.Context) DaemonStart {
	output, err := s.runner.Run(ctx, "pkexec", "systemctl", "start", daemonUnit)
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return DaemonStart{Outcome: Started}
	case errors.Is(err, exec.ErrNotFound):
		return DaemonStart{Outcome: NoPkexec}
	case errors.As(err, &exit) && (exit.ExitCode() == pkexecDismissed || exit.ExitCode() == pkexecNotAuthorized):
		return DaemonStart{Outcome: Refused}
	}
	detail := strings.TrimSpace(string(output))
	if detail == "" {
		detail = err.Error()
	}
	return DaemonStart{Outcome: StartFailed, Detail: detail}
}
