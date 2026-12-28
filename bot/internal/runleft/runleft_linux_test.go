package runleft_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/runleft"
)

// A process holds no environment to read while it is starting another program, and is ended all
// the same.
func TestEnd_EndsAProcessThatIsStartingAProgram(t *testing.T) {
	script := t.TempDir() + "/again"
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nexec \"$0\"\n"), 0o700))
	for i := range 40 {
		mark := runleft.Mark()
		cmd := exec.Command(script)
		cmd.Env = []string{mark}
		require.NoError(t, cmd.Start())
		time.Sleep(time.Duration(i%5) * time.Millisecond)

		runleft.End(mark, 0)

		ended := make(chan struct{})
		go func() { _ = cmd.Wait(); close(ended) }()
		select {
		case <-ended:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
			<-ended
			assert.Fail(t, "a process runs on", "round %d, process %s", i, strconv.Itoa(cmd.Process.Pid))
			return
		}
	}
}

// A process may start another and end after the list was read, so one reading that names none is
// not enough.
func TestEnd_EndsAChildStartedWhileTheListWasRead(t *testing.T) {
	for i := range 40 {
		mark := runleft.Mark()
		left := filepath.Join(t.TempDir(), "left")
		cmd := exec.Command("sh", "-c", `sleep "$1"; sleep 30 >/dev/null 2>&1 & echo $! >"$0"`,
			left, fmt.Sprintf("0.%03d", i*5))
		cmd.Env = []string{mark, "PATH=" + os.Getenv("PATH")}
		require.NoError(t, cmd.Start())

		runleft.End(mark, 0)
		_ = cmd.Wait()

		raw, err := os.ReadFile(left)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			continue
		}
		if !assert.Eventually(t, func() bool { return !runs(pid) }, 2*time.Second, 10*time.Millisecond, "round %d, process %d runs on", i, pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			return
		}
	}
}

// runs is whether pid is a process that has not ended.
func runs(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")

	return err == nil && !strings.HasPrefix(string(stat[bytes.LastIndexByte(stat, ')')+1:]), " Z")
}
