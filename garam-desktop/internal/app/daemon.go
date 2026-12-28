package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// daemonUnit is the daemon's unit, the person's own systemd --user
// unit as garam-bot's packages install it (garam-bot ADR 0100,
// docs/operations/daemon-linux.md).
const daemonUnit = "garam-bot-daemon.service"

// daemonCommand is the daemon's own program, which the package's
// polkit actions let pkexec run to admit a person (garam-bot ADR 0057),
// set developer mode (ADR 0078) and move an earlier release's system
// service state (ADR 0100).
const daemonCommand = "garam-bot"

// systemStateDir is where the system service of a release before
// garam-bot ADR 0100 kept its state.
const systemStateDir = "/var/lib/garam-bot-daemon"

// leftMark is the file the app writes in the person's state folder
// when they start their daemon without the system service's state, so
// that the move is not offered again.
const leftMark = ".system-state-left"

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
	// SystemStateFound is a start that started nothing, because the
	// system service of an earlier release left its state and the
	// person's own holds nothing: the person is asked first whether to
	// move it (garam-bot ADR 0100 decision 4).
	SystemStateFound StartOutcome = "systemStateFound"
	// NoPkexec is a PC without pkexec, so nothing was asked.
	NoPkexec StartOutcome = "noPkexec"
	// Refused is a password not given or not accepted.
	Refused StartOutcome = "refused"
	// StartFailed is a start, or a move, that did not work.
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

// DaemonFolders are where the daemon's state is kept: the person's own
// daemon's and the earlier system service's.
type DaemonFolders struct {
	// State is the person's own daemon's state folder; empty where the
	// environment names none, and then nothing is moved.
	State string
	// SystemState is the system service's state folder.
	SystemState string
}

// UserDaemonFolders are the folders of this account's daemon, as its
// unit names them: $XDG_STATE_HOME/garam-bot, or
// $HOME/.local/state/garam-bot where XDG_STATE_HOME names no absolute
// path.
func UserDaemonFolders() DaemonFolders {
	folders := DaemonFolders{SystemState: systemStateDir}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return folders
		}
		state = filepath.Join(home, ".local", "state")
	}
	folders.State = filepath.Join(state, "garam-bot")
	return folders
}

// DaemonService starts the PC's daemon, the person's own service, which
// its client cannot reach while it is down, moves an earlier system
// service's state to it once the person agrees, admits this account to
// a daemon run as a system service, sets whether it runs the host
// sandbox's workspaces in developer mode. It gives the daemon no login:
// a bot's engine runs on the PC's own login (garam-bot ADR 0099).
type DaemonService struct {
	runner  Runner
	folders DaemonFolders
	seats   SeatSandboxer
}

// SeatSandboxer keeps the seats' bots in a sandbox when the PC is made
// to run bots with none.
type SeatSandboxer interface {
	SandboxRegistered(ctx context.Context) error
}

// NewDaemonService returns the service over runner, which keeps the
// daemon's state in folders, and has the bots of seats require a sandbox
// before developer mode is turned on.
func NewDaemonService(runner Runner, folders DaemonFolders, seats SeatSandboxer) *DaemonService {
	return &DaemonService{runner: runner, folders: folders, seats: seats}
}

// Start enables and starts the person's own daemon, which needs no
// password. Where the system service of an earlier release left its
// state and the person's own holds nothing, it starts nothing and
// answers SystemStateFound, so that the person is asked before either
// is touched: MoveSystemState or StartLeavingSystemState follows their
// answer.
func (s *DaemonService) Start(ctx context.Context) DaemonStart {
	if s.systemStateToMove() {
		return DaemonStart{Outcome: SystemStateFound}
	}
	return s.start(ctx)
}

// unrunUnit is what systemd says of a unit that is set to run, is not
// running, and has not been asked to start since the person's systemd
// started. A unit that ran and was stopped, or whose start failed, has
// its times set.
var unrunUnit = map[string]string{
	"LoadState":             "loaded",
	"UnitFileState":         "enabled",
	"ActiveState":           "inactive",
	"ActiveEnterTimestamp":  "",
	"InactiveExitTimestamp": "",
}

// StartUnrunDaemon starts the person's daemon where its unit is enabled
// and was never started in this login, as right after the package's
// install, which enables it from the next login (ADR-0359). One the
// person stopped, disabled or masked, and one whose start failed, is
// left for them to start, as is every case that cannot be read. It is a
// function so that no screen is bound to it.
func StartUnrunDaemon(ctx context.Context, s *DaemonService) {
	args := []string{"--user", "show"}
	for _, name := range slices.Sorted(maps.Keys(unrunUnit)) {
		args = append(args, "--property="+name)
	}
	output, err := s.runner.Run(ctx, "systemctl", append(args, daemonUnit)...)
	if err != nil {
		slog.DebugContext(ctx, "the daemon's unit was not read", "error", err)
		return
	}
	read := map[string]string{}
	for line := range strings.Lines(string(output)) {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			read[name] = value
		}
	}
	for name, want := range unrunUnit {
		if got, ok := read[name]; !ok || got != want {
			return
		}
	}
	// As the button starts it, enabling too: that has systemd reload, so
	// that it keeps the unit's times after the person stops it.
	if started := s.Start(ctx); started.Outcome == StartFailed {
		slog.WarnContext(ctx, "the daemon did not start", "detail", started.Detail)
	}
}

// StartLeavingSystemState starts the person's own daemon with its own
// state, leaving the system service's where it is, and marks the
// person's state so that the move is not offered again.
func (s *DaemonService) StartLeavingSystemState(ctx context.Context) DaemonStart {
	if s.folders.State != "" {
		if err := os.MkdirAll(s.folders.State, 0o700); err != nil {
			return DaemonStart{Outcome: StartFailed, Detail: err.Error()}
		}
		mark := filepath.Join(s.folders.State, leftMark)
		if err := os.WriteFile(mark, []byte("the earlier system service's state was left in "+s.folders.SystemState+"\n"), 0o600); err != nil {
			return DaemonStart{Outcome: StartFailed, Detail: err.Error()}
		}
	}
	return s.start(ctx)
}

// MoveSystemState moves the system service's state to the person's own
// daemon, which the person agreed to, and then starts that daemon. The
// person's daemon is stopped first, so that nothing writes its state
// folder while the state is copied, and the folder is made the
// person's alone. The daemon's own command copies it as root, through
// pkexec, which asks for an administrator's password, under a polkit
// action bound to it alone; it refuses a folder that is not this
// account's, empty and mode 0700, turns the system service off and
// leaves its state in place (garam-bot ADR 0100 decision 4).
func (s *DaemonService) MoveSystemState(ctx context.Context) DaemonStart {
	if !s.systemStateToMove() {
		return DaemonStart{Outcome: StartFailed, Detail: "there is no earlier system service's state to move into an empty state folder"}
	}
	if output, err := s.runner.Run(ctx, "systemctl", "--user", "stop", daemonUnit); err != nil {
		return failedStart(output, err)
	}
	if err := os.MkdirAll(s.folders.State, 0o700); err != nil {
		return DaemonStart{Outcome: StartFailed, Detail: err.Error()}
	}
	// MkdirAll leaves a folder that was there as it was.
	if err := os.Chmod(s.folders.State, 0o700); err != nil {
		return DaemonStart{Outcome: StartFailed, Detail: err.Error()}
	}
	output, err := s.runner.Run(ctx, "pkexec", daemonCommand, "system-state", "move", s.folders.State)
	result, detail := classify(output, err)
	switch result {
	case askRan:
		return s.start(ctx)
	case askNoPkexec:
		return DaemonStart{Outcome: NoPkexec}
	case askRefused:
		return DaemonStart{Outcome: Refused}
	default:
		return DaemonStart{Outcome: StartFailed, Detail: detail}
	}
}

// systemStateToMove reports whether the system service's state is
// there and the person's own state folder holds nothing, which is
// where a move may fill it. A folder that cannot be read is not taken
// as empty.
func (s *DaemonService) systemStateToMove() bool {
	if s.folders.State == "" || s.folders.SystemState == "" {
		return false
	}
	if info, err := os.Lstat(s.folders.SystemState); err != nil || !info.IsDir() {
		return false
	}
	entries, err := os.ReadDir(s.folders.State)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true
	case err != nil:
		return false
	}
	return len(entries) == 0
}

// start enables and starts the person's own unit.
func (s *DaemonService) start(ctx context.Context) DaemonStart {
	if output, err := s.runner.Run(ctx, "systemctl", "--user", "enable", "--now", daemonUnit); err != nil {
		return failedStart(output, err)
	}
	return DaemonStart{Outcome: Started}
}

// failedStart is a systemctl run that did not work, with what it said.
func failedStart(output []byte, err error) DaemonStart {
	detail := strings.TrimSpace(string(output))
	if detail == "" {
		detail = err.Error()
	}
	return DaemonStart{Outcome: StartFailed, Detail: detail}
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
// of the host sandbox's workspaces. A bot of a seat is never run with no
// sandbox (ADR-0394): the daemon holds back one whose declaration requires
// a sandbox, so each is made to require one first, and nothing is changed
// where one cannot be.
func (s *DaemonService) SetDeveloperMode(ctx context.Context, on bool) DaemonDeveloperMode {
	state := "off"
	if on {
		state = "on"
	}
	if on && s.seats != nil {
		if err := s.seats.SandboxRegistered(ctx); err != nil {
			return DaemonDeveloperMode{Outcome: DeveloperFailed, Detail: err.Error()}
		}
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
