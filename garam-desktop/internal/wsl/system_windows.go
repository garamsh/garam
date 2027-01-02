package wsl

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// System is the PC's own wsl.exe.
func System() (Exe, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return Exe{}, fmt.Errorf("find the system's folder: %w", err)
	}
	return Exe{Path: filepath.Join(dir, "wsl.exe")}, nil
}

// hideWindow keeps a console window from showing for a run.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// private has folder, and what is made in it, be the account's, the
// system's and the administrators' alone, whatever the folder above allows
// (ADR-0477 decision 42).
func private(folder string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("find the account: %w", err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return fmt.Errorf("say who may read %s: %w", folder, err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("say who may read %s: %w", folder, err)
	}
	if err := windows.SetNamedSecurityInfo(folder, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("keep %s to the account: %w", folder, err)
	}
	return nil
}

// Private has folder, and what is made in it, be the account's, the
// system's and the administrators' alone, whatever the folder above allows.
func Private(folder string) error { return private(folder) }
