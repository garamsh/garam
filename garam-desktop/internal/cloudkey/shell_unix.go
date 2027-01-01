//go:build !windows

package cloudkey

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// shell is command as a person's shell runs it. Ending ctx ends it and
// what it started.
func shell(ctx context.Context, _, command string) *exec.Cmd {
	c := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // the owner's own
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = time.Second
	return c
}
