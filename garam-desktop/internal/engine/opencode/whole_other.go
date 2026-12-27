//go:build !unix

package opencode

import "os/exec"

// endWhole ends cmd alone where its time is over.
func endWhole(*exec.Cmd) func() { return func() {} }
