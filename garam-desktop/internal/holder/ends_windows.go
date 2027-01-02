package holder

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What has a holder end is an event of every session of the PC, so that
// the app of another session of the account reaches it. Its name is
// drawn anew by each holder and kept in dir, which is the account's
// own, as any account can make an event of a name that it knows.
const endPrefix = `Global\garam-linux-holder-end-`

func endFile(dir string, pid int) string { return filepath.Join(dir, fmt.Sprintf("end-%d", pid)) }

// endEvent is the name of the event that dir holds for the holder pid.
func endEvent(dir string, pid int) (*uint16, error) {
	drawn, err := os.ReadFile(endFile(dir, pid))
	if err != nil {
		return nil, err
	}
	return windows.UTF16PtrFromString(endPrefix + string(drawn))
}

// drawEnd gives the holder pid a name and keeps it in dir.
func drawEnd(dir string, pid int) (*uint16, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	if err := os.WriteFile(endFile(dir, pid), []byte(hex.EncodeToString(random[:])), 0o600); err != nil {
		return nil, err
	}
	return endEvent(dir, pid)
}

// accountAlone is the access of what only this account and the system
// open.
func accountAlone() (*windows.SecurityAttributes, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)(A;;GA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return nil, err
	}
	attributes := &windows.SecurityAttributes{SecurityDescriptor: descriptor}
	attributes.Length = uint32(unsafe.Sizeof(*attributes))
	return attributes, nil
}

// ToldToEnd is closed once TellToEnd was called with dir for this
// process, pid, or ctx ended: a process of Windows without a window is
// sent no signal.
func ToldToEnd(ctx context.Context, dir string, pid int) (<-chan struct{}, error) {
	name, err := drawEnd(dir, pid)
	if err != nil {
		return nil, fmt.Errorf("make what ends the holder: %w", err)
	}
	access, err := accountAlone()
	if err != nil {
		return nil, fmt.Errorf("make what ends the holder: %w", err)
	}
	// One that is there already is another's, and CreateEvent says so.
	told, err := windows.CreateEvent(access, 1, 0, name)
	if err != nil {
		if told != 0 {
			err = errors.Join(err, windows.CloseHandle(told))
		}
		return nil, fmt.Errorf("make what ends the holder: %w", err)
	}
	ended := make(chan struct{})
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("make what ends the holder: %w", err), windows.CloseHandle(told))
	}
	unwait := context.AfterFunc(ctx, func() { _ = windows.SetEvent(stop) })
	go func() {
		defer close(ended)
		defer func() {
			unwait()
			_, _ = windows.CloseHandle(told), windows.CloseHandle(stop)
		}()
		_, _ = windows.WaitForMultipleObjects([]windows.Handle{told, stop}, false, windows.INFINITE)
	}()
	return ended, nil
}

// TellToEnd has the holder that is pid end its Linux in order.
func TellToEnd(dir string, pid int) error {
	name, err := endEvent(dir, pid)
	if err != nil {
		return err
	}
	told, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if err != nil {
		return fmt.Errorf("reach the holder of garam's Linux: %w", err)
	}
	return errors.Join(windows.SetEvent(told), windows.CloseHandle(told))
}

// TakesItsRunsWithIt has every program that this one starts from now end as
// this one does, however that is. A run of wsl.exe that stayed would hold
// the Linux of a holder that is gone.
func TakesItsRunsWithIt() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("make the job of the holder: %w", err)
	}
	limit := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limit)), uint32(unsafe.Sizeof(limit))); err != nil {
		return errors.Join(fmt.Errorf("limit the job of the holder: %w", err), windows.CloseHandle(job))
	}
	// The handle is left open: the system closes it as this process ends,
	// which ends what is in the job.
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		return errors.Join(fmt.Errorf("enter the job of the holder: %w", err), windows.CloseHandle(job))
	}
	return nil
}
