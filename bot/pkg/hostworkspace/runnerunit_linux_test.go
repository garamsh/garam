package hostworkspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// socketCalls opens a vsock by each of the two ways there are, and says how each call ended.
func socketCalls() int {
	fd, err := unix.Socket(unix.AF_VSOCK, unix.SOCK_STREAM, 0)
	if err == nil {
		_ = unix.Close(fd)
	}
	fmt.Println("socket", errnoOf(err))

	return ioUringCalls()
}

// socketCallsAndSandboxed makes socketCalls of its own process, and then of a sandbox's command.
func socketCallsAndSandboxed() int {
	socketCalls()
	s, err := NewSandbox(SandboxConfig{HelperArgs: []string{"sandbox-guest"}})
	if err == nil {
		var code int
		code, err = s.bubblewrap.once(context.Background(), s.sandbox([]string{guestHelperPath, "socket-calls"}),
			streams{out: os.Stdout, err: os.Stdout})
		if err == nil {
			return code
		}
	}
	fmt.Println(err)

	return exitFailed
}

// TestRunnerUnit_OpensNoSocketPastItsAddressFamilies holds a process of the package's runner unit, and a
// sandbox's command under it, to no vsock: not by socket(2), which the unit's address families refuse, and not
// by io_uring, which would open one with no such call.
func TestRunnerUnit_OpensNoSocketPastItsAddressFamilies(t *testing.T) {
	requireUnits(t)
	self, err := os.Executable()
	require.NoError(t, err)
	args := slices.Concat([]string{"--user", "--wait", "--pipe", "--collect", "--quiet"},
		runnerProperties(t), []string{"--", self, "runner-unit-calls"})

	out, err := exec.CommandContext(t.Context(), "systemd-run", args...).CombinedOutput() //nolint:gosec // the test's own

	require.NoError(t, err, string(out))
	const refused = "socket EAFNOSUPPORT\nsetup EPERM\nenter EPERM\nregister EPERM\n"
	assert.Equal(t, refused+refused, string(out), "the unit's own process, then a sandbox's command")
}
