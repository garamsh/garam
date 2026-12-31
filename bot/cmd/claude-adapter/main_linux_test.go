package main

import (
	"bytes"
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

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// adapterVariable has the test's binary run as the adapter.
const adapterVariable = "GARAM_TEST_ADAPTER"

func TestMain(m *testing.M) {
	if os.Getenv(adapterVariable) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// leaves is a program that detaches a process with no environment and ends. Its first argument's
// place is where the process's identifier is written.
const leaves = `#!/bin/sh
env -i setsid sh -c 'echo $$ >"$0.part"; mv "$0.part" "$0"; exec sleep 60' 'PIDFILE' >/dev/null 2>&1 &
`

// What a harness's command detaches is the adapter's child, so that it is found with no environment.
func TestAdapter_IsTheParentOfWhatItsHarnessDetaches(t *testing.T) {
	dir := t.TempDir()
	harness, left := filepath.Join(dir, "claude"), filepath.Join(dir, "left")
	require.NoError(t, os.WriteFile(harness, []byte(strings.ReplaceAll(leaves, "PIDFILE", left)), 0o700))
	adapter := exec.Command(os.Args[0])
	adapter.Env = []string{adapterVariable + "=1", "PATH=" + os.Getenv("PATH"), "CLAUDE_COMMAND=" + harness,
		v1alpha1.SocketVariable + "=" + filepath.Join(dir, "socket")}
	adapter.Stderr = os.Stderr
	require.NoError(t, adapter.Start())
	t.Cleanup(func() { _ = adapter.Process.Kill(); _ = adapter.Wait() })

	var pid int
	require.Eventually(t, func() bool {
		raw, _ := os.ReadFile(left)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(raw)))

		return pid > 1
	}, 10*time.Second, 10*time.Millisecond)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

	assert.Eventually(t, func() bool { return parentOf(pid) == adapter.Process.Pid }, 10*time.Second, 10*time.Millisecond)
}

// parentOf is the parent of pid, 0 where it runs no more.
func parentOf(pid int) int {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	parent, _ := strconv.Atoi(strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))[1])

	return parent
}
