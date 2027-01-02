package linuxsetup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/garam-desktop/internal/holder"
)

// holderName is the holder's program, which lies beside the app's.
const holderName = "garam-linux-holder.exe"

func holderPath() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find the holder of garam's Linux: %w", err)
	}
	return filepath.Join(filepath.Dir(self), holderName), nil
}

// OpenHolder starts the holder's program, which goes on after the app.
func OpenHolder(ctx context.Context) error {
	path, err := holderPath()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := exec.Command(path, holder.ByApp) //nolint:gosec // a program of this app
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("run the holder of garam's Linux: %w", err)
	}
	return cmd.Process.Release()
}

// IsHolder says whether the process pid runs the program that holds
// garam's Linux, of this app or of one that stood elsewhere.
func IsHolder(pid int) bool {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)) //nolint:gosec // a process number
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(process) }()
	path := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(path)) //nolint:gosec // a constant
	if err := windows.QueryFullProcessImageName(process, 0, &path[0], &n); err != nil {
		return false
	}
	return strings.EqualFold(filepath.Base(windows.UTF16ToString(path[:n])), holderName)
}
