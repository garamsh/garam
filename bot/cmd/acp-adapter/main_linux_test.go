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

// The agent asked for its version ends with everything it started, one with no environment among it.
func TestAdapter_EndsWhatItsAgentDetached(t *testing.T) {
	dir := t.TempDir()
	left := filepath.Join(dir, "left")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "opencode"), []byte(strings.ReplaceAll(leaves, "PIDFILE", left)+
		"while [ ! -e '"+left+"' ]; do sleep 0.01; done\n"), 0o700))
	socket := filepath.Join(dir, "socket")
	adapter := exec.Command(os.Args[0], "opencode")
	adapter.Env = []string{adapterVariable + "=1", "PATH=" + dir + ":" + os.Getenv("PATH"), v1alpha1.SocketVariable + "=" + socket}
	adapter.Stderr = os.Stderr
	require.NoError(t, adapter.Start())
	t.Cleanup(func() { _ = adapter.Process.Kill(); _ = adapter.Wait() })

	// The adapter listens once it has asked.
	require.Eventually(t, func() bool { _, err := os.Stat(socket); return err == nil }, 20*time.Second, 10*time.Millisecond)

	raw, err := os.ReadFile(left)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	assert.True(t, err != nil || bytes.Contains(stat, []byte(") Z ")), "process %d runs on", pid)
}
