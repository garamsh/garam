package guest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

// cleanHome is a worker's home with a clone that holds nothing of its own:
// its commits are the base, its ignored files are ignored by a committed
// rule.
func cleanHome(t *testing.T) (home, copied, base string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	copied = filepath.Join(home, "copy")
	require.NoError(t, os.MkdirAll(copied, 0o700))
	botGit(t, copied, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(copied, ".gitignore"), "node_modules/\n")
	put(t, filepath.Join(copied, "file"), "one\n")
	botGit(t, copied, "add", ".")
	botGit(t, copied, "commit", "--quiet", "-m", "one")
	put(t, filepath.Join(copied, "node_modules", "a", "b.js"), "x")
	put(t, filepath.Join(home, ".home", ".cache", "x"), "x")

	return home, copied, botGit(t, copied, "rev-parse", "HEAD")
}

func ask(t *testing.T, home string, kept ...string) UnsavedAnswer {
	t.Helper()
	answer, err := unsaved(UnsavedRequest{Home: home, Kept: kept})
	require.NoError(t, err)

	return answer
}

func TestUnsaved_WhatIsElsewhereIsProved(t *testing.T) {
	home, copied, base := cleanHome(t)
	// The adapter's repository, as it begins one, and a task's worktree.
	repo := filepath.Join(home, "repo")
	require.NoError(t, os.MkdirAll(repo, 0o700))
	botGit(t, repo, "init", "--quiet", "-b", "main")
	botGit(t, repo, "-c", "user.email=bot@garam.invalid", "commit", "--quiet", "--allow-empty", "-m", "start")
	botGit(t, repo, "worktree", "add", "--quiet", "-b", "task", filepath.Join(home, "tasks", "1"))

	got := ask(t, home, base)

	assert.True(t, got.Proved, "%+v", got)
	assert.Len(t, got.Repositories, 3)
	assert.Positive(t, got.Bytes)

	put(t, filepath.Join(copied, "file"), "two\n")
	botGit(t, copied, "commit", "--quiet", "-am", "two")
	pushed := botGit(t, copied, "rev-parse", "HEAD")
	assert.False(t, ask(t, home, base).Proved)
	assert.True(t, ask(t, home, base, pushed).Proved, "brought back")
	botGit(t, copied, "update-ref", "refs/remotes/origin/main", pushed)
	botGit(t, copied, "remote", "add", "origin", "https://example.com/it.git")
	assert.True(t, ask(t, home, base).Proved, "pushed")
}

func TestUnsaved_WhatIsOnlyHere(t *testing.T) {
	for _, tc := range []struct {
		name string
		make func(t *testing.T, home, copied string)
	}{
		{"an untracked file where status hides them", func(t *testing.T, _, copied string) {
			botGit(t, copied, "config", "status.showUntrackedFiles", "no")
			put(t, filepath.Join(copied, "new"), "x")
		}},
		{"a change under skip-worktree", func(t *testing.T, _, copied string) {
			botGit(t, copied, "update-index", "--skip-worktree", "file")
			put(t, filepath.Join(copied, "file"), "two\n")
		}},
		{"a change under assume-unchanged", func(t *testing.T, _, copied string) {
			botGit(t, copied, "update-index", "--assume-unchanged", "file")
			put(t, filepath.Join(copied, "file"), "two\n")
		}},
		{"a file of a linked worktree", func(t *testing.T, home, copied string) {
			tree := filepath.Join(home, "tree")
			botGit(t, copied, "worktree", "add", "--quiet", "-b", "side", tree)
			put(t, filepath.Join(tree, "new"), "x")
		}},
		{"a worktree outside the folder", func(t *testing.T, _, copied string) {
			botGit(t, copied, "worktree", "add", "--quiet", "-b", "side", filepath.Join(t.TempDir(), "tree"))
		}},
		{"a file only staged", func(t *testing.T, _, copied string) {
			put(t, filepath.Join(copied, "file"), "two\n")
			botGit(t, copied, "add", "file")
			put(t, filepath.Join(copied, "file"), "one\n")
		}},
		{"a file hidden by info/exclude", func(t *testing.T, _, copied string) {
			put(t, filepath.Join(copied, ".git", "info", "exclude"), "secret\n")
			put(t, filepath.Join(copied, "secret"), "x")
		}},
		{"a file hidden by a .gitignore that is not committed", func(t *testing.T, _, copied string) {
			put(t, filepath.Join(copied, "sub", ".gitignore"), "*\n")
			put(t, filepath.Join(copied, "sub", "secret"), "x")
		}},
		{"a setting that is not known", func(t *testing.T, _, copied string) {
			botGit(t, copied, "config", "core.worktree", copied)
		}},
		{"a stash", func(t *testing.T, _, copied string) {
			put(t, filepath.Join(copied, "file"), "two\n")
			botGit(t, copied, "stash", "--quiet")
		}},
		{"a commit of a detached HEAD", func(t *testing.T, _, copied string) {
			botGit(t, copied, "checkout", "--quiet", "--detach")
			botGit(t, copied, "commit", "--quiet", "--allow-empty", "-m", "loose")
		}},
		{"a tag of a file", func(t *testing.T, _, copied string) {
			put(t, filepath.Join(copied, "kept"), "x")
			blob := botGit(t, copied, "hash-object", "-w", "kept")
			botGit(t, copied, "tag", "only-here", blob)
			require.NoError(t, os.Remove(filepath.Join(copied, "kept")))
		}},
		{"a repository of the worker's own", func(t *testing.T, home, _ string) {
			own := filepath.Join(home, ".home", "own")
			require.NoError(t, os.MkdirAll(own, 0o700))
			botGit(t, own, "init", "--quiet")
			botGit(t, own, "commit", "--quiet", "--allow-empty", "-m", "mine")
		}},
		{"a lock left", func(t *testing.T, _, copied string) {
			put(t, filepath.Join(copied, ".git", "index.lock"), "")
		}},
		{"a merge that did not end", func(t *testing.T, _, copied string) {
			put(t, filepath.Join(copied, ".git", "MERGE_HEAD"), botGit(t, copied, "rev-parse", "HEAD")+"\n")
		}},
		{"a broken repository", func(t *testing.T, _, copied string) {
			require.NoError(t, os.Remove(filepath.Join(copied, ".git", "HEAD")))
		}},
		{"a push to a folder of the machine", func(t *testing.T, _, copied string) {
			remote := filepath.Join(t.TempDir(), "remote.git")
			botGit(t, copied, "init", "--quiet", "--bare", remote)
			botGit(t, copied, "commit", "--quiet", "--allow-empty", "-m", "two")
			botGit(t, copied, "remote", "add", "origin", remote)
			botGit(t, copied, "push", "--quiet", "origin", "main")
		}},
		{"a .git that is none inside a repository", func(t *testing.T, home, copied string) {
			require.NoError(t, os.MkdirAll(filepath.Join(copied, "inner", ".git"), 0o700))
		}},
		{"a folder that cannot be read", func(t *testing.T, home, _ string) {
			dir := filepath.Join(home, "shut")
			require.NoError(t, os.Mkdir(dir, 0o000))
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // the test's own
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, copied, base := cleanHome(t)
			require.True(t, ask(t, home, base).Proved, "control")

			tc.make(t, home, copied)

			got := ask(t, home, base)
			assert.False(t, got.Proved, "%+v", got)
		})
	}
}

// git runs its upkeep after a commit without waiting for it, so its lock
// is there for a moment in a folder nothing is wrong with, and stays where
// the upkeep was ended with the worker's sandbox.
func TestUnsaved_TheLockOfGitsUpkeepHidesNothing(t *testing.T) {
	home, copied, base := cleanHome(t)
	put(t, filepath.Join(copied, ".git", "objects", "maintenance.lock"), "")

	got := ask(t, home, base)

	assert.True(t, got.Proved, "%+v", got)
}

// Proved is of the repositories, so what lies outside them has to be named.
func TestUnsaved_NamesWhatIsOutsideEveryRepository(t *testing.T) {
	home, copied, base := cleanHome(t)
	put(t, filepath.Join(home, "notes"), "x")
	put(t, filepath.Join(home, ".home", "report.md"), "x")

	got := ask(t, home, base)

	assert.Equal(t, []string{".home/report.md", "notes"}, got.Files)
	assert.True(t, got.Proved, "%+v", got)

	require.NoError(t, os.RemoveAll(filepath.Join(copied, ".git")))
	assert.Contains(t, ask(t, home, base).Files, "copy/file", "what a removed .git leaves")
}

func TestUnsaved_ACommitOnlyInASubmodule(t *testing.T) {
	home, copied, _ := cleanHome(t)
	lib := filepath.Join(t.TempDir(), "lib")
	require.NoError(t, os.MkdirAll(lib, 0o700))
	botGit(t, lib, "init", "--quiet", "-b", "main")
	botGit(t, lib, "commit", "--quiet", "--allow-empty", "-m", "lib")
	botGit(t, copied, "submodule", "--quiet", "add", lib, "lib")
	botGit(t, filepath.Join(copied, "lib"), "remote", "set-url", "origin", "https://example.com/lib.git")
	botGit(t, copied, "commit", "--quiet", "-m", "with lib")
	outer := botGit(t, copied, "rev-parse", "HEAD")
	require.True(t, ask(t, home, outer).Proved, "control: %+v", ask(t, home, outer))

	sub := filepath.Join(copied, "lib")
	botGit(t, sub, "commit", "--quiet", "--allow-empty", "-m", "only here")
	botGit(t, copied, "commit", "--quiet", "-am", "point at it")
	outer = botGit(t, copied, "rev-parse", "HEAD")

	assert.False(t, ask(t, home, outer).Proved)
	// With no checkout the commit is in the module's folder still.
	botGit(t, copied, "submodule", "--quiet", "deinit", "--force", "lib")
	assert.False(t, ask(t, home, outer).Proved)
}

// Whatever git command fails, the answer is not that all is saved.
func TestUnsaved_AFailedGitCommandIsNeverProved(t *testing.T) {
	home, copied, base := cleanHome(t)
	botGit(t, copied, "worktree", "add", "--quiet", "-b", "side", filepath.Join(home, "tree"))
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	count := filepath.Join(bin, "count")
	script := "#!/bin/sh\nn=$(($(cat " + count + ") + 1))\necho $n >" + count +
		"\n[ $n = \"$FAIL_AT\" ] && exit 128\nexec " + real + " \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700)) //nolint:gosec // a program
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	run := func(failAt int) UnsavedAnswer {
		put(t, count, "0\n")
		t.Setenv("FAIL_AT", strconv.Itoa(failAt))
		return ask(t, home, base)
	}
	require.True(t, run(0).Proved, "control")
	raw, err := os.ReadFile(count)
	require.NoError(t, err)
	calls, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	require.Greater(t, calls, 10)

	for i := 1; i <= calls; i++ {
		assert.False(t, run(i).Proved, "with call %d of %d failed", i, calls)
	}
}

// Each of these is caught by a second check too, so the first is asked for
// by what it alone says.
func TestUnsaved_SaysWhy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		make   func(t *testing.T, copied string)
		reason string
	}{
		{"a stash", func(t *testing.T, copied string) {
			put(t, filepath.Join(copied, "file"), "two\n")
			botGit(t, copied, "stash", "--quiet")
		}, UnsavedStash},
		{"an exclusion with nothing to hide yet", func(t *testing.T, copied string) {
			put(t, filepath.Join(copied, ".git", "info", "exclude"), "secret\n")
		}, UnsavedShape},
		{"an attribute", func(t *testing.T, copied string) {
			put(t, filepath.Join(copied, ".git", "info", "attributes"), "* -text\n")
		}, UnsavedShape},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, copied, base := cleanHome(t)

			tc.make(t, copied)

			got := ask(t, home, base)
			assert.False(t, got.Proved)
			require.Len(t, got.Repositories, 1)
			assert.Contains(t, got.Repositories[0].Reasons, tc.reason)
		})
	}
}

// gitlink commits lib as a submodule that was not made: its folder is
// empty.
func gitlink(t *testing.T, repo string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "lib"), 0o700))
	botGit(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+botGit(t, repo, "rev-parse", "HEAD")+",lib")
	botGit(t, repo, "commit", "--quiet", "-m", "lib")
}

func TestUnsaved_AnEmptyFolderOfASubmoduleIsNothing(t *testing.T) {
	home, copied, _ := cleanHome(t)
	gitlink(t, copied)

	got := ask(t, home, botGit(t, copied, "rev-parse", "HEAD"))

	assert.True(t, got.Proved, "%+v", got)
}

func TestUnsaved_AFileInAFolderOfASubmoduleThatWasNotMadeIsOnlyHere(t *testing.T) {
	home, copied, _ := cleanHome(t)
	gitlink(t, copied)
	put(t, filepath.Join(copied, "lib", "stub.c"), "x")

	got := ask(t, home, botGit(t, copied, "rev-parse", "HEAD"))

	assert.False(t, got.Proved, "%+v", got)
}

func TestUnsaved_RunsNoProgramOfASubmodule(t *testing.T) {
	home, copied, _ := cleanHome(t)
	gitlink(t, copied)
	head := botGit(t, copied, "rev-parse", "HEAD")
	sub := filepath.Join(copied, "lib")
	botGit(t, sub, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(sub, ".gitattributes"), "* filter=x\n")
	put(t, filepath.Join(sub, "f"), "x")
	botGit(t, sub, "add", ".")
	botGit(t, sub, "commit", "--quiet", "-m", "sub")
	mark := filepath.Join(t.TempDir(), "ran")
	botGit(t, sub, "config", "filter.x.clean", "touch "+mark+"; cat")
	put(t, filepath.Join(sub, "f"), "y")

	got := ask(t, home, head)

	assert.False(t, got.Proved)
	assert.NoFileExists(t, mark)
}

// A home as the adapter leaves it after a task and a conversation.
func TestUnsaved_WhatAnAdapterWritesIsNoWork(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home := &v1alpha1.Home{Soul: "who", Instructions: "how"}
	_, err = agenthome.Prepare(root, agenthome.ConfigFolder{}, home, "task-1")
	require.NoError(t, err)
	conversation := agenthome.NewConversation(root, "chat")
	_, err = agenthome.PrepareConversation(root, agenthome.ConfigFolder{}, home, "task-2", conversation)
	require.NoError(t, err)
	require.NoError(t, conversation.Keep("session-1"))
	require.NoError(t, agenthome.KeepRunSession(root, "task-2", "session-1"))
	require.FileExists(t, filepath.Join(root, "SOUL.md"))

	got := ask(t, root)

	assert.True(t, got.Proved, "%+v", got)

	put(t, filepath.Join(root, "conversations", "notes.json"), "{}")
	got = ask(t, root)
	assert.Equal(t, []string{"conversations/notes.json"}, got.Files, "a file beside the records")
	assert.True(t, got.Proved, "proved is of the repositories")
}

func TestElsewhere(t *testing.T) {
	for address, want := range map[string]bool{
		"https://example.com/a.git": true, "ssh://git@example.com/a.git": true, "git@example.com:a.git": true,
		"": false, "/workspace/copy": false, "../copy": false, "file:///tmp/r.git": false, "http://example.com/a": false,
		"git://example.com/a": false, "https://localhost/a": false, "ssh://127.0.0.1/a": false, "git@LOCALHOST.:a": false,
		"https://[::1]/a": false, "ext::sh -c x": false,
	} {
		assert.Equal(t, want, elsewhere(address), address)
	}
}
