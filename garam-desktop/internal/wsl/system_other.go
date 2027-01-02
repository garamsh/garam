//go:build !windows

package wsl

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// System is the PC's own wsl.exe, which Windows alone has.
func System() (Exe, error) { return Exe{}, fmt.Errorf("WSL is Windows': %w", errors.ErrUnsupported) }

func hideWindow(*exec.Cmd) {}

func private(folder string) error { return os.Chmod(folder, 0o700) }
