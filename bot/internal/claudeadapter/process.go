package claudeadapter

import (
	"errors"
	"io"
	"os/exec"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/internal/runleft"
)

// stopGrace is how long a stopped run has to end, and to end what it started, before it is killed.
const stopGrace = 5 * time.Second

// processes are the processes of one run.
type processes struct {
	cmd *exec.Cmd
	// mark is the entry of the environment of each, by which runleft finds them.
	mark string
	// out is the end of the harness's output the adapter reads.
	out io.Closer
	// ended is closed once the harness itself has ended and was waited for.
	ended chan struct{}
}

// group has cmd, not started yet and its output read from out, lead a process group, its processes
// marked, and end by stop where its context does.
func group(cmd *exec.Cmd, out io.Closer) *processes {
	p := &processes{cmd: cmd, out: out, mark: runleft.Mark(), ended: make(chan struct{})}
	cmd.Env = append(cmd.Env, p.mark)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = p.stop
	cmd.WaitDelay = stopGrace

	return p
}

// stop asks the run to end, as Claude Code ends its own shell commands when it is asked, and kills what
// is left after stopGrace. A process holding the harness's output open would keep the run from ending,
// so the killing does not wait for the output's end. One the killing does not find may hold it still, as
// one with a session and an environment of its own, so the reading of it is ended too.
func (p *processes) stop() error {
	go func() {
		select {
		case <-p.ended:
		case <-time.After(stopGrace):
			p.kill()
			_ = p.out.Close()
		}
	}()

	return syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
}

// kill kills every process of the run: its group, and those that carry its mark.
func (p *processes) kill() {
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
	// What it cannot end now is EndLeft's.
	_ = runleft.End(p.mark, 0)
}

// bySignal is whether err, of a Wait, says a signal ended the process: itself, or what it ran, which a
// shell answers as 128 and the signal's number.
func bySignal(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)

	return ok && (status.Signaled() || status.ExitStatus() > 128)
}
