package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// daemonUnit is the daemon's system unit, as garam-bot's packages
// install it (garam-bot docs/operations/daemon-linux.md).
const daemonUnit = "garam-bot-daemon.service"

// daemonCommand is the daemon's own program, which the package's
// polkit actions let pkexec run to admit a person (garam-bot ADR 0057),
// set developer mode (ADR 0078) and import an engine login (ADR 0089).
const daemonCommand = "garam-bot"

// pkexec's exit codes for a dialog the person dismissed and for an
// authorization it could not obtain (pkexec(1)).
const (
	pkexecDismissed     = 126
	pkexecNotAuthorized = 127
)

// Runner runs a program and answers its combined output.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
	// RunInput is Run with input on the program's standard input.
	RunInput(ctx context.Context, input []byte, name string, args ...string) ([]byte, error)
}

// ExecRunner is the Runner of the system's programs.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// RunInput implements Runner.
func (ExecRunner) RunInput(ctx context.Context, input []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(input)
	return cmd.CombinedOutput()
}

// ask is what one pkexec run came to, before a caller names it for its
// own outcome.
type ask int

const (
	// askRan is a program pkexec ran and that succeeded.
	askRan ask = iota
	// askNoPkexec is a PC without pkexec, so nothing was asked.
	askNoPkexec
	// askRefused is a password not given or not accepted.
	askRefused
	// askFailed is a run that was allowed and did not work.
	askFailed
)

// classify says what one pkexec run came to, and what the programs
// said where it failed.
func classify(output []byte, err error) (ask, string) {
	switch {
	case err == nil:
		return askRan, ""
	case errors.Is(err, exec.ErrNotFound):
		return askNoPkexec, ""
	}
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && (exit.ExitCode() == pkexecDismissed || exit.ExitCode() == pkexecNotAuthorized) {
		return askRefused, ""
	}
	detail := strings.TrimSpace(string(output))
	if detail == "" {
		detail = err.Error()
	}
	return askFailed, detail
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

// AdmitOutcome says what asking for this account's admission came to.
type AdmitOutcome string

// The outcomes of an admit.
const (
	Admitted AdmitOutcome = "admitted"
	// AdmitNoPkexec is a PC without pkexec, so nothing was asked.
	AdmitNoPkexec AdmitOutcome = "noPkexec"
	// AdmitRefused is a password not given or not accepted.
	AdmitRefused AdmitOutcome = "refused"
	// AdmitFailed is an admit that was allowed and did not work.
	AdmitFailed AdmitOutcome = "failed"
)

// DaemonAdmit is the answer of an admit.
type DaemonAdmit struct {
	Outcome AdmitOutcome `json:"outcome"`
	// Detail is what the programs said, where Outcome is failed.
	Detail string `json:"detail"`
}

// DeveloperOutcome says what asking for the daemon's developer mode
// to change came to.
type DeveloperOutcome string

// The outcomes of a change of developer mode.
const (
	DeveloperChanged DeveloperOutcome = "changed"
	// DeveloperNoPkexec is a PC without pkexec, so nothing was asked.
	DeveloperNoPkexec DeveloperOutcome = "noPkexec"
	// DeveloperRefused is a password not given or not accepted.
	DeveloperRefused DeveloperOutcome = "refused"
	// DeveloperFailed is a change that was allowed and did not work.
	DeveloperFailed DeveloperOutcome = "failed"
)

// DaemonDeveloperMode is the answer of a change of developer mode.
type DaemonDeveloperMode struct {
	Outcome DeveloperOutcome `json:"outcome"`
	// Detail is what the programs said, where Outcome is failed.
	Detail string `json:"detail"`
}

// DaemonService starts the PC's daemon, which its client cannot reach
// while it is down, admits this account to it, sets whether it runs
// the host sandbox's workspaces in developer mode, and gives it this
// account's own login of an engine.
type DaemonService struct {
	runner Runner
	logins EngineLogins
}

// NewDaemonService returns the service over runner, which reads this
// account's engine logins from logins.
func NewDaemonService(runner Runner, logins EngineLogins) *DaemonService {
	return &DaemonService{runner: runner, logins: logins}
}

// Start asks the system to start the daemon's unit, through pkexec,
// which asks the person for their password.
func (s *DaemonService) Start(ctx context.Context) DaemonStart {
	output, err := s.runner.Run(ctx, "pkexec", "systemctl", "start", daemonUnit)
	result, detail := classify(output, err)
	switch result {
	case askRan:
		return DaemonStart{Outcome: Started}
	case askNoPkexec:
		return DaemonStart{Outcome: NoPkexec}
	case askRefused:
		return DaemonStart{Outcome: Refused}
	default:
		return DaemonStart{Outcome: StartFailed, Detail: detail}
	}
}

// Admit asks the system to admit this account to the daemon, through
// pkexec, which asks the person for their password once. The daemon
// then lets the account reach its socket by an ACL entry, with no
// restart and no new login session (garam-bot ADR 0057).
func (s *DaemonService) Admit(ctx context.Context) DaemonAdmit {
	output, err := s.runner.Run(ctx, "pkexec", daemonCommand, "admit", strconv.Itoa(os.Getuid()))
	result, detail := classify(output, err)
	switch result {
	case askRan:
		return DaemonAdmit{Outcome: Admitted}
	case askNoPkexec:
		return DaemonAdmit{Outcome: AdmitNoPkexec}
	case askRefused:
		return DaemonAdmit{Outcome: AdmitRefused}
	default:
		return DaemonAdmit{Outcome: AdmitFailed, Detail: detail}
	}
}

// SetDeveloperMode asks the system to start the daemon in developer
// mode, or no longer, and to restart it, through pkexec, which asks the
// person for their password. The daemon's own command writes the file
// its start script reads and restarts the unit, under a polkit action
// bound to it alone (garam-bot ADR 0078); a restart ends the processes
// of the host sandbox's workspaces, which start again.
func (s *DaemonService) SetDeveloperMode(ctx context.Context, on bool) DaemonDeveloperMode {
	state := "off"
	if on {
		state = "on"
	}
	output, err := s.runner.Run(ctx, "pkexec", daemonCommand, "developer-mode", state)
	result, detail := classify(output, err)
	switch result {
	case askRan:
		return DaemonDeveloperMode{Outcome: DeveloperChanged}
	case askNoPkexec:
		return DaemonDeveloperMode{Outcome: DeveloperNoPkexec}
	case askRefused:
		return DaemonDeveloperMode{Outcome: DeveloperRefused}
	default:
		return DaemonDeveloperMode{Outcome: DeveloperFailed, Detail: detail}
	}
}
