//go:build unix

package opencode

import (
	"os/exec"
	"syscall"
)

// endWhole has what cmd started end with it where its time is over, and
// answers what ends the rest of it once cmd has ended by itself.
func endWhole(cmd *exec.Cmd) func() {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	end := func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Cancel = end
	return func() {
		if cmd.Process != nil {
			_ = end() // none may be left
		}
	}
}
