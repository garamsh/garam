package holder

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestOnWindows_AHolderIsToldToEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	require.Error(t, TellToEnd(os.Getpid()), "nothing waits yet")

	told, err := ToldToEnd(ctx, os.Getpid())
	require.NoError(t, err)
	select {
	case <-told:
		t.Fatal("it ends though nothing told it to")
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, TellToEnd(os.Getpid()))

	select {
	case <-told:
	case <-time.After(5 * time.Second):
		t.Fatal("it was not told")
	}
}

// holding says this test binary is a holder, which starts a run and waits.
const holding = "GARAM_TEST_HOLDER_HOLDS"

func TestOnWindows_TheRunsOfAHolderEndWithIt(t *testing.T) {
	if os.Getenv(holding) != "" {
		require.NoError(t, TakesItsRunsWithIt())
		run := exec.Command("ping", "-n", "600", "127.0.0.1")
		require.NoError(t, run.Start())
		_, _ = os.Stdout.WriteString("run " + strconv.Itoa(run.Process.Pid) + "\n")
		time.Sleep(time.Hour)
	}
	self, err := os.Executable()
	require.NoError(t, err)
	holder := exec.Command(self, "-test.run=^TestOnWindows_TheRunsOfAHolderEndWithIt$")
	holder.Env = append(os.Environ(), holding+"=1")
	out, err := holder.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, holder.Start())
	t.Cleanup(func() { _ = holder.Process.Kill() })
	lines := bufio.NewScanner(out)
	pid := 0
	for pid == 0 && lines.Scan() {
		if said, ok := strings.CutPrefix(lines.Text(), "run "); ok {
			pid, err = strconv.Atoi(said)
			require.NoError(t, err)
		}
	}
	require.NotZero(t, pid)
	run, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	require.NoError(t, err)
	defer func() { _ = windows.CloseHandle(run) }()

	require.NoError(t, holder.Process.Kill())

	what, err := windows.WaitForSingleObject(run, 10_000)
	require.NoError(t, err)
	assert.Equal(t, uint32(windows.WAIT_OBJECT_0), what, "the run is there still")
}
