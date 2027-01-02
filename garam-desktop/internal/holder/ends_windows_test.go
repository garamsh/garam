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
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestOnWindows_AHolderIsToldToEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	require.ErrorIs(t, TellToEnd(dir, os.Getpid()), windows.ERROR_FILE_NOT_FOUND, "nothing waits yet")

	told, err := ToldToEnd(ctx, dir, os.Getpid())
	require.NoError(t, err)
	select {
	case <-told:
		t.Fatal("it ends though nothing told it to")
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, TellToEnd(dir, os.Getpid()))

	select {
	case <-told:
	case <-time.After(5 * time.Second):
		t.Fatal("it was not told")
	}
}

// The app of another session of the account ends the holder, and no
// other account reaches it or knows its name beforehand.
func TestOnWindows_WhatEndsAHolderIsOfEverySessionAndOfTheAccountAlone(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	told, err := ToldToEnd(ctx, dir, os.Getpid())
	require.NoError(t, err)
	t.Cleanup(func() { cancel(); <-told })
	name, err := endEvent(dir, os.Getpid())
	require.NoError(t, err)
	first := windows.UTF16PtrToString(name)
	assert.True(t, strings.HasPrefix(first, `Global\`))
	assert.Len(t, strings.TrimPrefix(first, endPrefix), 32)

	event, err := windows.OpenEvent(windows.READ_CONTROL, false, name)
	require.NoError(t, err)
	defer func() { _ = windows.CloseHandle(event) }()
	descriptor, err := windows.GetSecurityInfo(event, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	require.NoError(t, err)
	dacl, _, err := descriptor.DACL()
	require.NoError(t, err)
	var who []string
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		require.NoError(t, windows.GetAce(dacl, i, &ace))
		who = append(who, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String())
	}
	assert.ElementsMatch(t, []string{"S-1-5-18", user.User.Sid.String()}, who)

	again, err := drawEnd(dir, os.Getpid())
	require.NoError(t, err)
	assert.NotEqual(t, first, windows.UTF16PtrToString(again), "a name that is known beforehand can be taken")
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
