//go:build unix

package loginrun

import (
	"os/exec"
	"syscall"
)

// ownGroup puts the run in a process group of its own, so that ending it ends what it started.
func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// killRun kills the run and every process of its group.
func killRun(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
	}
}
