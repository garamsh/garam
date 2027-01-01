package runleft_test

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/runleft"
)

const (
	othersPart = "GARAM_BOT_OTHERS_PART"
	noProc     = 3
)

// EndOthers kills all that it sees, so the test runs it in a system of its own processes: a namespace
// whose first process is the test, with its own /proc. It skips where a host lets no one make one,
// unless GARAM_BOT_REQUIRE_USERNS says that it must.
func TestEndOthers_EndsAProcessThatLeftItsGroupAndClearedItsEnvironment(t *testing.T) {
	switch os.Getenv(othersPart) {
	case "first":
		beFirst(t)
		return
	case "between":
		out, err := part(t.Name(), "ender").CombinedOutput()
		require.NoError(t, err, string(out))
		return
	case "ender":
		// Never in a system that is not the test's own.
		require.Equal(t, "first", os.Getenv("GARAM_BOT_OTHERS_SYSTEM"))
		first, err := os.Readlink("/proc/1/exe")
		require.NoError(t, err)
		self, err := os.Executable()
		require.NoError(t, err)
		require.Equal(t, self, first)
		require.NoError(t, runleft.EndOthers())
		return
	}
	child := part(t.Name(), "first")
	child.Env = append(child.Env, "GARAM_BOT_OTHERS_SYSTEM=first")
	child.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
	}
	out, err := child.CombinedOutput()
	var exited *exec.ExitError
	if refused := err != nil && !errors.As(err, &exited); refused || exited != nil && exited.ExitCode() == noProc {
		if os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
			t.Fatalf("GARAM_BOT_REQUIRE_USERNS is set but this host lets the test make no system: %v: %s", err, out)
		}
		t.Skipf("this host lets the test make no system: %v: %s", err, out)
	}
	require.NoError(t, err, string(out))
}

// part runs the test named again, as the part given.
func part(test, as string) *exec.Cmd {
	cmd := exec.Command("/proc/self/exe", "-test.run=^"+test+"$", "-test.v")
	cmd.Env = append(os.Environ(), othersPart+"="+as)

	return cmd
}

// beFirst is the first process of the test's system. It starts a process as a run leaves one, and has
// EndOthers called by a descendant of another of its processes.
func beFirst(t *testing.T) {
	require.Equal(t, 1, os.Getpid())
	if syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, "") != nil ||
		syscall.Mount("proc", "/proc", "proc", 0, "") != nil {
		os.Exit(noProc)
	}
	sleep, err := exec.LookPath("sleep")
	require.NoError(t, err)
	left := exec.Command(sleep, "60")
	left.Env = []string{}
	left.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, left.Start())
	ended := make(chan error, 1)
	go func() { ended <- left.Wait() }()

	// The one between ends well only where EndOthers left it and this process be.
	out, err := part(t.Name(), "between").CombinedOutput()

	require.NoError(t, err, string(out))
	select {
	case err := <-ended:
		assert.ErrorContains(t, err, "killed")
	case <-time.After(5 * time.Second):
		t.Fatal("the process that was left goes on")
	}
}
