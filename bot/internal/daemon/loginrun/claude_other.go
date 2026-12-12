//go:build !unix

package loginrun

import "os/exec"

func ownGroup(*exec.Cmd) {}

// killRun kills the run's process; a host without process groups has no group to end.
func killRun(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
