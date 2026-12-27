package hostworkspace

import (
	"context"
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
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	code, err := s.bubblewrap.once(ctx, s.sandbox(argv), streams{err: stderr})
	if errors.Is(err, context.DeadlineExceeded) {
		return 0, fmt.Errorf("a sandbox running %s did not end within %s", argv[0], within)
	}

	return code, err
}

// streams are the standard streams of a sandbox's one command, each empty or discarded where nil.
type streams struct {
	in       io.Reader
	out, err io.Writer
}

// onceWaitDelay is how long the streams of a command that has ended may still be copied: a reader
// that gives nothing more does not hold its caller.
const onceWaitDelay = time.Second

// once runs a sandbox whose stage is run to its end and answers its command's exit code, 128 and the
// signal's number where a signal ended it. The end of ctx kills it with its sandbox, and the answer
// is then ctx's error.
func (b bubblewrap) once(ctx context.Context, spec sandboxSpec, std streams) (int, error) {
	args := b.args(spec)
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the sandbox builds every argument
	cmd.Env = []string{"PATH=" + workspacePath}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = std.in, std.out, std.err
	cmd.ExtraFiles = spec.inherit
	cmd.WaitDelay = onceWaitDelay
	// The sandbox dies with the thread that started it, which waits for it, so with the caller.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}

	started := make(chan error, 1)
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the sandbox
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		started <- nil
		done <- cmd.Wait()
	}()
	if err := <-started; err != nil {
		return 0, fmt.Errorf("start the sandbox: %w", err)
	}
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return 0, ctx.Err()
	}
	var exit *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		return 0, nil
	case errors.As(err, &exit):
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return exit.ExitCode(), nil
	default:
		return 0, err
	}
}
