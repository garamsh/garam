package wsl

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ThisPC is the one the app runs on, with the disks in folder.
func ThisPC(folder string) (PC, error) {
	exe, err := System()
	if err != nil {
		return PC{}, err
	}
	return PC{
		WSL: exe, Folder: folder, Forbidden: forbidden, Machines: func() (bool, error) { return hasService(machinesService) },
		Memory: installedMemory, Free: freeRoom,
		Elevate: func(ctx context.Context, args ...string) (int, error) { return elevate(ctx, exe.Path, args...) },
	}, nil
}

// policyKey holds WSL's policies (intune/WSL.admx of microsoft/WSL).
const policyKey = `SOFTWARE\Policies\WSL`

func forbidden() (bool, error) { return policyForbids(registry.LOCAL_MACHINE, policyKey) }

func policyForbids(root registry.Key, path string) (_ bool, err error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read WSL's policy: %w", err)
	}
	defer func() { err = errors.Join(err, key.Close()) }()
	allowed, _, err := key.GetIntegerValue("AllowWSL")
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read WSL's policy: %w", err)
	}
	return allowed == 0, nil
}

// machinesService is Windows' Host Compute Service.
const machinesService = "vmcompute"

// hasService says whether Windows has a service of that name, which any
// account may ask.
func hasService(name string) (_ bool, err error) {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false, err
	}
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false, fmt.Errorf("open Windows' services: %w", err)
	}
	defer func() { err = errors.Join(err, windows.CloseServiceHandle(manager)) }()
	service, err := windows.OpenService(manager, wide, windows.SERVICE_QUERY_STATUS)
	switch {
	case errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST):
		return false, nil
	// A service that may not be asked of is there.
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return true, nil
	case err != nil:
		return false, fmt.Errorf("ask for the service %s: %w", name, err)
	}
	return true, windows.CloseServiceHandle(service)
}

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	physicalMemory  = kernel32.NewProc("GetPhysicallyInstalledSystemMemory")
	shell32         = windows.NewLazySystemDLL("shell32.dll")
	shellExecuteExW = shell32.NewProc("ShellExecuteExW")
)

// installedMemory is the memory in the PC, not what is left beside the
// graphics (ADR-0477 decision 34).
func installedMemory() (uint64, error) {
	var kilobytes uint64
	if ok, _, err := physicalMemory.Call(uintptr(unsafe.Pointer(&kilobytes))); ok == 0 {
		return 0, fmt.Errorf("read the PC's memory: %w", err)
	}
	return kilobytes << 10, nil
}

func freeRoom(folder string) (uint64, error) {
	path, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(path, &free, nil, nil); err != nil {
		return 0, fmt.Errorf("read the room beside %s: %w", folder, err)
	}
	return free, nil
}

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	window     windows.HWND
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   windows.Handle
	idList     uintptr
	class      *uint16
	classKey   windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x40
	seeMaskNoAsync        = 0x100
)

// elevate runs file as an administrator, which Windows asks the person
// for, waits for it and answers its exit code. Ending ctx leaves the
// program running: an installer is not cut.
func elevate(ctx context.Context, file string, args ...string) (int, error) {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = syscall.EscapeArg(a)
	}
	var err error
	utf16 := func(s string) *uint16 {
		p, e := windows.UTF16PtrFromString(s)
		err = errors.Join(err, e)
		return p
	}
	info := shellExecuteInfo{
		mask: seeMaskNoCloseProcess | seeMaskNoAsync, verb: utf16("runas"), file: utf16(file),
		parameters: utf16(strings.Join(quoted, " ")), show: windows.SW_HIDE,
	}
	if err != nil {
		return 0, err
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := shellExecuteExW.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, ErrRefused
		}
		return 0, fmt.Errorf("start %s as an administrator: %w", file, err)
	}
	defer func() { _ = windows.CloseHandle(info.process) }()
	for ctx.Err() == nil {
		event, err := windows.WaitForSingleObject(info.process, 200)
		if err != nil {
			return 0, fmt.Errorf("wait for %s: %w", file, err)
		}
		if event == windows.WAIT_OBJECT_0 {
			var code uint32
			if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
				return 0, fmt.Errorf("read how %s ended: %w", file, err)
			}
			return int(code), nil
		}
	}
	return 0, ctx.Err()
}
