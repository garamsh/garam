//go:build linux

package agenthome_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/agenthome"
)

func TestPrepare_TenAtOnceOnOneHomeEachGetAWorktree(t *testing.T) {
	for round := range 5 {
		root, cfgs := filepath.Join(t.TempDir(), "w"), t.TempDir()
		var wg sync.WaitGroup
		errs := make([]error, 10)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = agenthome.Prepare(root, folder(filepath.Join(cfgs, fmt.Sprint(i))), home(), fmt.Sprintf("t%d", i))
			}()
		}
		wg.Wait()
		for i, err := range errs {
			assert.NoError(t, err, "round %d task t%d", round, i)
		}
	}
}

// failingGit puts before git on PATH a git whose `worktree add` fails with message the first times calls, and answers
// how many adds were made.
func failingGit(t *testing.T, message string, times int) func() int {
	t.Helper()
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := fmt.Sprintf(`#!/bin/sh
case " $* " in *" worktree add "*)
  echo add >>%[1]q
  if [ "$(wc -l <%[1]q)" -le %[2]d ]; then echo %[3]q >&2; exit 128; fi
esac
exec %[4]q "$@"
`, calls, times, message, real)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	return func() int {
		made, err := os.ReadFile(calls)
		require.NoError(t, err)

		return strings.Count(string(made), "add")
	}
}

func TestPrepare_AStepThatMetALockIsMadeAgainUpToThreeTimes(t *testing.T) {
	const held = "fatal: Unable to create '/w/repo/.git/index.lock': File exists."

	adds := failingGit(t, held, 3)
	task, err := agenthome.Prepare(t.TempDir(), folder(t.TempDir()), home(), "t1")
	require.NoError(t, err)
	assert.DirExists(t, task.Dir)
	assert.Equal(t, 4, adds())

	adds = failingGit(t, held, 4)
	_, err = agenthome.Prepare(t.TempDir(), folder(t.TempDir()), home(), "t1")
	require.ErrorContains(t, err, "index.lock")
	assert.Equal(t, 4, adds())
}

func TestPrepare_AStepThatFailedOtherwiseIsNotMadeAgain(t *testing.T) {
	adds := failingGit(t, "fatal: No space left on device", 1)

	_, err := agenthome.Prepare(t.TempDir(), folder(t.TempDir()), home(), "t1")

	require.ErrorContains(t, err, "No space left")
	assert.Equal(t, 1, adds())
}

func TestPrepare_TheMemoryNoteSaysOtherConversationsMayBeWriting(t *testing.T) {
	task, err := agenthome.Prepare(t.TempDir(), folder(t.TempDir()), home(), "t1")

	require.NoError(t, err)
	assert.Contains(t, task.Prompt, "Other conversations of yours may be writing these notes")
}

func TestPrepare_AWorkerHasNoMemory(t *testing.T) {
	t.Setenv(agenthome.WorkerVariable, "true")
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte("- likes tea"), 0o644))

	task, err := agenthome.Prepare(root, folder(t.TempDir()), home(), "t1")

	require.NoError(t, err)
	assert.Contains(t, task.Prompt, "I am Mira.")
	assert.NotContains(t, task.Prompt, "likes tea")
	assert.NotContains(t, task.Prompt, "memory")
	assert.NoDirExists(t, filepath.Join(root, "memory"))
}
