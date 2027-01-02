package linuxsetup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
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

// HasHolder says whether the holder's program lies beside the app's, which
// a release that has it not runs no bot by.
func HasHolder() bool {
	path, err := holderPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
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

// tellEnd asks pid to end, which one that is gone needs not.
func tellEnd(folder bridge.Folder, pid int) error {
	if err := holder.TellToEnd(string(folder), pid); !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return err
	}
	return nil
}

// OpenLoginSettings opens the system's settings at the programs that start
// at sign-in.
func OpenLoginSettings() error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	page, err := windows.UTF16PtrFromString("ms-settings:startupapps")
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, page, nil, nil, windows.SW_SHOWNORMAL)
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
