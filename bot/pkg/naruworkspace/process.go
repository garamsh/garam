package naruworkspace

import (
	"context"
	"fmt"
	"time"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// MaxProcessRun is the longest one process session runs before the Machine API ends it (spec
// release 10): a caller that wants a process to last starts the next session when it has ended.
const MaxProcessRun = machineapi.MaxSessionSeconds * time.Second

// Process is where a long-running command of a Machine is.
type Process struct {
	// Running is whether the command is still running.
	Running bool
	// ExitCode is the command's exit code once it has ended, and 128 plus the signal when a signal or
	// its timeout ended it.
	ExitCode int32
	// Reason says why a session ended without running to its exit, as the Machine API words it.
	Reason string
}

// StartProcess starts command in the running Machine name as the exec session id, which the Machine
// API's streamed exec sessions give a command that outlasts a single call (naru ADR 0148, mvmd
// spec release 10). It is idempotent by id: a repeat of the same request answers the session as it
// is, and another command under the id is ErrConflict. timeout is the session's bound, at most
// MaxProcessRun, and zero is the Machine API's default.
func (p *Provider) StartProcess(
	ctx context.Context, name v1alpha1.Name, id string, command []string, timeout time.Duration,
) (Process, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return Process{}, err
	}
	if timeout > MaxProcessRun {
		return Process{}, fmt.Errorf("%w: a process session runs at most %s", v1alpha1.ErrInvalid, MaxProcessRun)
	}
	session, err := p.api.StartExecSession(ctx, string(name), id,
		machineapi.ExecSessionRequest{Command: command, TimeoutSeconds: seconds(timeout)})
	if err != nil {
		return Process{}, translate("start the process "+id+" in the Machine "+string(name), err)
	}

	return processOf(session), nil
}

// processOf is the Process an exec session is.
func processOf(session machineapi.ExecSession) Process {
	exit := session.ExitCode
	if session.Signal != 0 {
		exit = 128 + session.Signal
	}

	return Process{Running: session.State == machineapi.ExecRunning, ExitCode: exit, Reason: session.Reason}
}
