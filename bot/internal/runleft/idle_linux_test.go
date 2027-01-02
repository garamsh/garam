package runleft_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/runleft"
)

// idlePart marks the process of the test that adopts, which is its own so that no other test's
// processes become its children.
const idlePart = "GARAM_BOT_TEST_IDLE_REAPER"

func TestReapIdle_WhatBecameItsChild_IsCollectedUntilItStartsAProcess(t *testing.T) {
	if os.Getenv(idlePart) == "" {
		self, err := os.Executable()
		require.NoError(t, err)
		cmd := exec.Command(self, "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), idlePart+"=1")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return
	}
	require.NoError(t, runleft.Adopt())
	// detached starts a process whose parent ends at once, and answers its number.
	detached := func() string {
		out, err := exec.Command("sh", "-c", "sleep 0.2 >/dev/null 2>&1 & echo $!").Output()
		require.NoError(t, err)
		return strings.TrimSpace(string(out))
	}
	there := func(pid string) bool {
		_, err := os.Stat("/proc/" + pid)
		return err == nil
	}

	first := detached()
	go runleft.ReapIdle(context.Background())

	assert.Eventually(t, func() bool { return !there(first) }, 10*time.Second, 20*time.Millisecond)

	runleft.Starting()
	second := detached()

	// The control: it ends as the first did, and is kept, since it may now be one that is waited for.
	assert.Eventually(t, func() bool {
		stat, err := os.ReadFile("/proc/" + second + "/stat")
		return err == nil && strings.Contains(string(stat), ") Z ")
	}, 10*time.Second, 20*time.Millisecond)
	time.Sleep(time.Second)
	assert.True(t, there(second))
}
