package bridge

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// getPeerPID is SIO_AF_UNIX_GETPEERPID of afunix.h.
const getPeerPID = 0x58000100

// peerUID is os.Geteuid where the process at the other end is this
// account's, as accounts of Windows have no number, and an error
// otherwise. It is a variable for the tests.
var peerUID = func(c net.Conn) (int, error) {
	pid, err := peerPID(c)
	if err == nil {
		err = sameAccount(pid)
	}
	if err != nil {
		return 0, err
	}
	return os.Geteuid(), nil
}

// peerPID is the process at the other end of a Unix socket.
func peerPID(c net.Conn) (uint32, error) {
	socket, ok := c.(syscall.Conn)
	if !ok {
		return 0, errors.New("the connection has no socket")
	}
	raw, err := socket.SyscallConn()
	if err != nil {
		return 0, err
	}
	var pid, length uint32
	var asked error
	if err := raw.Control(func(fd uintptr) {
		asked = windows.WSAIoctl(windows.Handle(fd), getPeerPID, nil, 0,
			(*byte)(unsafe.Pointer(&pid)), uint32(unsafe.Sizeof(pid)), &length, nil, 0)
	}); err != nil {
		return 0, err
	}
	if asked != nil {
		return 0, fmt.Errorf("find the process at the other end: %w", asked)
	}
	return pid, nil
}

// sameAccount is why the process pid is not one of this account's.
func sameAccount(pid uint32) (err error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("find the account: %w", err)
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return fmt.Errorf("open the process %d: %w", pid, err)
	}
	defer func() { err = errors.Join(err, windows.CloseHandle(process)) }()
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return fmt.Errorf("read the account of the process %d: %w", pid, err)
	}
	defer func() { err = errors.Join(err, token.Close()) }()
	other, err := token.GetTokenUser()
	if err != nil {
		return fmt.Errorf("read the account of the process %d: %w", pid, err)
	}
	if !other.User.Sid.Equals(user.User.Sid) {
		return fmt.Errorf("the process %d is another account's", pid)
	}
	return nil
}
