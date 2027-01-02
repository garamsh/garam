package bridge

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// pipe is a pipe whose end ours this program keeps, and reads where toUs,
// and whose other end another program takes, or this one too where both.
//
// An os.Pipe of Windows is synchronous: its Close can wait without end
// for a Read or a Write that was only beginning. The end this program
// holds is overlapped, which Close cancels. A program's standard streams
// are synchronous, so theirs is, unless this program holds it.
func pipe(toUs, both bool) (ours, theirs *os.File, err error) {
	name := `\\.\pipe\garam-bridge-` + rand.Text()
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, nil, err
	}
	access := uint32(windows.GENERIC_READ)
	if toUs {
		access = windows.GENERIC_WRITE
	}
	// One instance, of this name alone and for this PC alone: whoever
	// came to it first would leave none for the open below, which fails.
	// Ours is duplex in either direction: Go waits only on a handle whose
	// attributes it may read, which an outbound end alone may not.
	server, err := windows.CreateNamedPipe(path,
		windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 64<<10, 64<<10, 0, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("make a pipe: %w", err)
	}
	var flags uint32
	if both {
		flags = windows.FILE_FLAG_OVERLAPPED
	}
	client, err := windows.CreateFile(path, access, 0, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("open a pipe: %w", err), windows.CloseHandle(server))
	}
	return os.NewFile(uintptr(server), name), os.NewFile(uintptr(client), name), nil
}
