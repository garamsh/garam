//go:build unix

package opencode

import (
	"os/exec"
	"syscall"
)

// endWhole has what cmd started end with it where its time is over.
func endWhole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
