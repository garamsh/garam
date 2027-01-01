package guest

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestShellsFor_TheEnginesChoiceComesFirst(t *testing.T) {
	assert.Equal(t, []string{"/usr/bin/zsh", "/bin/bash", "/bin/sh"}, shellsFor("/usr/bin/zsh"))
	assert.Equal(t, []string{"/usr/local/bin/bash", "/bin/bash", "/bin/sh"}, shellsFor("/usr/local/bin/bash"))
	for _, other := range []string{"", "/usr/bin/fish", "zsh"} {
		assert.Equal(t, []string{"/bin/bash", "/bin/sh"}, shellsFor(other), "SHELL=%q", other)
	}
}

// A signal that reaches the thread reading the runner's answer interrupts
// the read, and what ended the command is still heard.
func TestEnded_ASignalDoesNotLoseWhatEndedTheCommand(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	require.NoError(t, err)
	command, runner := fds[0], fds[1]
	// As beside holds it.
	socket := os.NewFile(uintptr(command), "move")
	t.Cleanup(func() { _, _ = socket.Close(), unix.Close(runner) })
	// As move leaves the socket: a read with a timeout is never restarted.
	wait := unix.NsecToTimeval(moveWait.Nanoseconds())
	require.NoError(t, unix.SetsockoptTimeval(command, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &wait))

	thread, said := make(chan int, 1), make(chan string, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		thread <- unix.Gettid()
		said <- ended(socket)
	}()
	tid := <-thread
	require.Eventually(t, func() bool { return reads(tid, command) }, moveWait, time.Millisecond)

	// The signal the Go runtime itself sends its threads.
	require.NoError(t, unix.Tgkill(os.Getpid(), tid, unix.SIGURG))
	select {
	case got := <-said:
		t.Fatalf("the answer was given up on, as %q", got)
	case <-time.After(100 * time.Millisecond):
	}
	_, err = unix.Write(runner, []byte("why\n"))
	require.NoError(t, err)

	assert.Equal(t, "why", <-said)
}

// reads reports whether the thread tid is blocked reading fd.
func reads(tid, fd int) bool {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/self/task/%d/syscall", tid))
	return err == nil && strings.HasPrefix(string(raw), fmt.Sprintf("%d %#x ", unix.SYS_READ, fd))
}
