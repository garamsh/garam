package hostworkspace

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// run runs argv in the checked sandbox, its standard error going to stderr, and answers its exit
// code; one that outlasts within is killed with its sandbox. A sandbox that could not be built
// answers bubblewrap's or the helper's own code, which is not 0.
func (s *Sandbox) run(argv []string, stderr io.Writer, within time.Duration) (int, error) {
	args := s.bubblewrap.args(s.sandbox(argv))
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the sandbox builds every argument
	cmd.Env = []string{"PATH=" + workspacePath}
	cmd.Stderr = stderr
	// The sandbox dies with the thread that started it, which waits for it, so with the caller.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}

	type result struct {
		code int
		err  error
	}
	started := make(chan error, 1)
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the sandbox
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		started <- nil
		err := cmd.Wait()
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			code := exit.ExitCode()
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				code = 128 + int(status.Signal())
			}
			done <- result{code: code}
		default:
			done <- result{err: err}
		}
	}()
	if err := <-started; err != nil {
		return 0, fmt.Errorf("start the sandbox: %w", err)
	}
	select {
	case r := <-done:
		return r.code, r.err
	case <-time.After(within):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return 0, fmt.Errorf("a sandbox running %s did not end within %s", argv[0], within)
	}
}
