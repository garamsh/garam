package hostworkspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// errnoOf names how a call ended.
func errnoOf(err error) string {
	var errno syscall.Errno
	switch {
	case err == nil:
		return "works"
	case errors.As(err, &errno):
		return unix.ErrnoName(errno)
	default:
		return err.Error()
	}
}

// filterCalls installs a filter that allows everything with each set of seccomp's flags, and says how each ended.
func filterCalls() int {
	runtime.LockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		fmt.Println("no_new_privs", errnoOf(err))
		return exitFailed
	}
	allow := []unix.SockFilter{{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW}}
	program := unix.SockFprog{Len: 1, Filter: &allow[0]}
	for _, call := range []struct {
		name  string
		flags uintptr
	}{
		{"wait", unix.SECCOMP_FILTER_FLAG_NEW_LISTENER | unix.SECCOMP_FILTER_FLAG_WAIT_KILLABLE_RECV},
		{"plain", 0},
		{"tsync", unix.SECCOMP_FILTER_FLAG_TSYNC},
	} {
		_, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, call.flags,
			uintptr(unsafe.Pointer(&program))) //nolint:gosec // the kernel reads the filter from it
		var err error
		if errno != 0 {
			err = errno
		}
		fmt.Println(call.name, errnoOf(err))
	}

	return 0
}

// TestSandbox_RefusesAWaitThatCannotBeFrozen holds that a sandbox's command installs a filter of its own, and
// none whose notifications the kernel could not freeze a process in.
func TestSandbox_RefusesAWaitThatCannotBeFrozen(t *testing.T) {
	requireSandbox(t)
	s, err := NewSandbox(SandboxConfig{HelperArgs: []string{"sandbox-guest"}})
	require.NoError(t, err)
	var out bytes.Buffer
	code, err := s.bubblewrap.once(context.WithoutCancel(t.Context()),
		s.sandbox([]string{guestHelperPath, "filter-calls"}), streams{out: &out, err: &out})
	require.NoError(t, err)
	require.Zero(t, code, out.String())
	assert.Equal(t, "wait EINVAL\nplain works\ntsync works\n", out.String())
}

// ioUringCalls makes each io_uring call and says how it ended.
func ioUringCalls() int {
	for _, call := range []struct {
		name   string
		number uintptr
	}{{"setup", unix.SYS_IO_URING_SETUP}, {"enter", unix.SYS_IO_URING_ENTER}, {"register", unix.SYS_IO_URING_REGISTER}} {
		_, _, errno := unix.Syscall(call.number, 0, 0, 0)
		fmt.Println(call.name, errnoOf(errno))
	}

	return 0
}

// TestSandbox_RefusesIOUringAndVsock holds that a sandbox's command is refused a vsock and every io_uring call,
// with the key calls refused and left open.
func TestSandbox_RefusesIOUringAndVsock(t *testing.T) {
	requireSandbox(t)
	s, err := NewSandbox(SandboxConfig{HelperArgs: []string{"sandbox-guest"}})
	require.NoError(t, err)
	for _, open := range []bool{false, true} {
		spec := s.sandbox([]string{guestHelperPath, "socket-calls"})
		spec.keyCalls = open
		var out bytes.Buffer
		code, err := s.bubblewrap.once(context.WithoutCancel(t.Context()), spec, streams{out: &out, err: &out})
		require.NoError(t, err)
		require.Zero(t, code, out.String())
		assert.Equal(t, "socket EAFNOSUPPORT\nsetup EPERM\nenter EPERM\nregister EPERM\n", out.String(), "key calls open %t", open)
	}
}

// keyCalls makes each key call and says how it ended. The key it adds is its own thread's.
func keyCalls() int {
	runtime.LockOSThread()
	_, err := unix.AddKey("user", "garam-test", []byte("x"), unix.KEY_SPEC_THREAD_KEYRING)
	fmt.Println("add_key", errnoOf(err))
	if err == nil {
		return 0
	}
	_, err = unix.RequestKey("user", "garam-test-absent", "", 0)
	fmt.Println("request_key", errnoOf(err))
	_, err = unix.KeyctlGetKeyringID(unix.KEY_SPEC_THREAD_KEYRING, false)
	fmt.Println("keyctl", errnoOf(err))
	for _, path := range keyLists {
		list, err := os.Open(path)
		_ = list.Close()
		fmt.Println(path, errnoOf(err))
	}

	return 0
}

// TestSandbox_RefusesTheKernelsKeyCalls holds that a sandbox's command is refused every key call and the lists of
// keys, and that the filter is what refuses the calls: with them left open, a key is added.
func TestSandbox_RefusesTheKernelsKeyCalls(t *testing.T) {
	requireSandbox(t)
	s, err := NewSandbox(SandboxConfig{HelperArgs: []string{"sandbox-guest"}})
	require.NoError(t, err)
	said := func(open bool) string {
		spec := s.sandbox([]string{guestHelperPath, "key-calls"})
		spec.keyCalls = open
		var out bytes.Buffer
		code, err := s.bubblewrap.once(context.WithoutCancel(t.Context()), spec, streams{out: &out, err: &out})
		require.NoError(t, err)
		require.Zero(t, code, out.String())

		return out.String()
	}
	assert.Equal(t, "add_key EPERM\nrequest_key EPERM\nkeyctl EPERM\n/proc/keys EACCES\n/proc/key-users EACCES\n", said(false))
	assert.Equal(t, "add_key works\n", said(true))
}

// holdSession gives this process a session keyring of the test's own, with one key in it, and becomes args.
func holdSession(args []string) int {
	runtime.LockOSThread()
	_, err := unix.KeyctlJoinSessionKeyring("garam-test-" + strconv.Itoa(os.Getpid()))
	if err == nil {
		_, err = unix.AddKey("user", "garam-test", []byte("x"), unix.KEY_SPEC_SESSION_KEYRING)
	}
	if err == nil {
		err = syscall.Exec(args[0], args, os.Environ()) //nolint:gosec // the test's own
	}
	fmt.Fprintln(os.Stderr, "hold a session keyring:", err)

	return exitFailed
}

// sessionKeys says how many keys this process's session keyring holds.
func sessionKeys() int {
	size, err := unix.KeyctlBuffer(unix.KEYCTL_READ, unix.KEY_SPEC_SESSION_KEYRING, nil, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read the session keyring:", err)
		return exitFailed
	}
	fmt.Println(size / 4) // each is a number of 32 bits

	return 0
}

// TestSandbox_HasASessionKeyringOfItsOwn holds the helper's net stage, given this program in bubblewrap's place, to
// an empty session keyring where the key calls are refused, and to its caller's where they are left open. The
// caller's is the test's, in a user namespace of its own.
func TestSandbox_HasASessionKeyringOfItsOwn(t *testing.T) {
	requireSandbox(t)
	self, err := os.Executable()
	require.NoError(t, err)
	keys := func(flags ...string) string {
		stage := slices.Concat([]string{self, "sandbox-guest", "net"}, flags, []string{"--", self, "session-keys"})
		outer := []string{"--unshare-user", "--unshare-net", "--uid", "0", "--gid", "0", "--cap-add", "ALL",
			"--die-with-parent", "--bind", "/", "/", "--dev", "/dev", "--proc", "/proc", "--", self, "hold-session"}
		out, err := exec.CommandContext(t.Context(), "bwrap", append(outer, stage...)...).CombinedOutput() //nolint:gosec // the test's own
		require.NoError(t, err, string(out))

		return strings.TrimSpace(string(out))
	}
	assert.Equal(t, "0", keys())
	assert.Equal(t, "1", keys("--key-calls"))
}
