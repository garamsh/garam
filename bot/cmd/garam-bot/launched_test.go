package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// launchedIn is a run the launcher started, with a tool that writes down what it is asked.
func launchedIn(t *testing.T, more map[string]string) (dir, asked string) {
	t.Helper()
	dir = t.TempDir()
	asked = filepath.Join(dir, "asked")
	tool := filepath.Join(dir, "tool")
	require.NoError(t, os.WriteFile(tool, []byte("#!/bin/sh\nls \"$(dirname \"$0\")\" > \""+asked+"\"\necho \"$@\" >> \""+asked+"\"\n"), 0o700)) //nolint:gosec // a program
	t.Setenv("GARAM_LAUNCH_RUN", dir)
	t.Setenv("GARAM_LAUNCH_TOOL", tool)
	for name, value := range more {
		t.Setenv(name, value)
	}

	return dir, asked
}

func marks(t *testing.T, dir string) []string {
	t.Helper()
	var left []string
	for _, name := range []string{"ready", "passed", "ended"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			left = append(left, name)
		}
	}

	return left
}

func TestLaunched_AVersionOnTrialRunsTheOneBeforeUntilItHasPassed(t *testing.T) {
	dir, asked := launchedIn(t, map[string]string{"GARAM_LAUNCH_TRIAL": "1", "GARAM_LAUNCH_BEFORE": "1.0.0", "GARAM_LAUNCH_BEFORE_DIR": "/before"})
	l := newLaunched(slog.New(slog.DiscardHandler))
	for _, name := range []string{"RUN", "TOOL", "TRIAL", "BEFORE", "BEFORE_DIR"} {
		_, there := os.LookupEnv(launchPrefix + name)
		assert.False(t, there, "what the daemon starts is given %s", name)
	}
	version, folder := l.runs()
	assert.Equal(t, [2]string{"1.0.0", "/before"}, [2]string{version, folder})
	assert.Empty(t, marks(t, dir))
	require.NoError(t, l.ready(t.Context()))
	assert.Equal(t, []string{"ready"}, marks(t, dir))

	require.Eventually(t, func() bool { return l.passed.Load() }, 5*time.Second, 10*time.Millisecond)
	version, _ = l.runs()
	assert.Empty(t, version, "it runs its own from now on")
	require.Eventually(t, func() bool {
		said, _ := os.ReadFile(asked)
		return len(said) > 0 && string(said[len(said)-7:]) == "settle\n"
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, []string{"ready", "passed"}, marks(t, dir))

	l.ends()
	ran, err := os.ReadFile(filepath.Join(dir, "ended"))
	require.NoError(t, err)
	assert.Equal(t, "1", string(ran))
}

func TestLaunched_AVersionThatPassedIsWatchedNoMore(t *testing.T) {
	dir, _ := launchedIn(t, nil)
	l := newLaunched(slog.New(slog.DiscardHandler))
	version, _ := l.runs()
	assert.Empty(t, version)
	require.NoError(t, l.ready(t.Context()))
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, []string{"ready"}, marks(t, dir))
}

func TestLaunched_ADaemonThatCannotTellGoesOnUnlessItsDataWouldBePutBack(t *testing.T) {
	for name, c := range map[string]struct {
		more map[string]string
		goes bool
	}{
		"passed":              {nil, true},
		"on trial":            {map[string]string{"GARAM_LAUNCH_TRIAL": "600"}, false},
		"it was ready before": {map[string]string{"GARAM_LAUNCH_TRIAL": "600", "GARAM_LAUNCH_WAS_READY": "1"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir, _ := launchedIn(t, c.more)
			l := newLaunched(slog.New(slog.DiscardHandler))
			require.NoError(t, os.RemoveAll(dir))
			assert.Equal(t, c.goes, l.ready(t.Context()) == nil)
		})
	}
}

func TestLaunched_NoLauncherNoMarks(t *testing.T) {
	l := newLaunched(slog.New(slog.DiscardHandler))
	require.NoError(t, l.ready(t.Context()))
	l.ends()
	version, _ := (*launched)(nil).runs()
	assert.Empty(t, version)
}

func TestRunDaemon_TellsTheLauncherOfItsStartBeforeItAnswersAndOfItsEnd(t *testing.T) {
	path, words := toldTo(t)
	t.Setenv("NOTIFY_SOCKET", path)
	dir, _ := launchedIn(t, nil)
	root := shortDir(t)
	t.Setenv("HOME", filepath.Join(root, "home"))
	cfg := aPersonsOwnService()
	serveIn(t, root, &cfg)
	cfg.sandbox.off = true
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- runDaemon(ctx, cfg) }()
	next := word(t, words)
	for ; next != "READY=1"; next = word(t, words) {
	}
	assert.Equal(t, []string{"ready"}, marks(t, dir))
	cancel()
	assert.Equal(t, "STOPPING=1", word(t, words))
	assert.Equal(t, []string{"ready", "ended"}, marks(t, dir), "the mark is left as the end is asked for, whatever follows")
	if err := <-ended; err != nil {
		require.ErrorIs(t, err, http.ErrServerClosed)
	}
}

func TestInstalledBeside_AnAdapterInTheProgramsOwnFolderIsTaken(t *testing.T) {
	assert.Equal(t, "/usr/lib/garam-bot/none-of-the-name", installedBeside("/usr/lib/garam-bot/none-of-the-name"))
	program, err := os.Executable()
	require.NoError(t, err)
	assert.Equal(t, program, installedBeside(filepath.Join("/usr/lib/garam-bot", filepath.Base(program))))
}
