//go:build linux

package agenthome_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

func home() *v1alpha1.Home {
	return &v1alpha1.Home{Soul: "I am Mira.", Instructions: "Be brief.", Config: []v1alpha1.HomeFile{
		{Path: "settings.json", Content: "{}"}, {Path: "skills/tidy/SKILL.md", Content: "tidy"},
	}}
}

func folder(dir string) agenthome.ConfigFolder {
	return agenthome.ConfigFolder{Dir: dir, Harness: "claude-code"}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(b)
}

func TestPrepare_WritesDefinitionWorktreeAndMemoryPrompt(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	require.NoError(t, os.MkdirAll(root, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte("- likes tea"), 0o644))

	task, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(root, "tasks", "t1"), task.Dir)
	assert.DirExists(t, task.Dir)
	assert.Equal(t, "I am Mira.", read(t, filepath.Join(root, "SOUL.md")))
	assert.Equal(t, "Be brief.", read(t, filepath.Join(root, "INSTRUCTIONS.md")))
	assert.Equal(t, "tidy", read(t, filepath.Join(cfg, "skills/tidy/SKILL.md")))
	assert.Equal(t, 0, strings.Index(task.Prompt, "I am Mira."), "the SOUL comes first")
	assert.Less(t, strings.Index(task.Prompt, "Be brief."), strings.Index(task.Prompt, "- likes tea"), "memory after instructions")
	email := strings.Index(task.Prompt, "email address of the account you are signed in with")
	assert.Greater(t, email, strings.Index(task.Prompt, "Be brief."), "every bot is told of the account's email, after its instructions")
	assert.Less(t, email, strings.Index(task.Prompt, "Your memory is"), "and before the memory, which carries less authority")
	assert.Contains(t, task.Prompt, filepath.Join(root, "memory"))
	assert.DirExists(t, filepath.Join(root, "memory"))
	assert.Contains(t, read(t, filepath.Join(root, "repo/.git/HEAD")), "main")
}

func TestPrepare_ThePromptCarriesTheConfigFilesTheHarnessIsNotToFindInTheFolder(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	given := home()
	given.Config = append(given.Config, v1alpha1.HomeFile{Path: "CLAUDE.md", Content: "Answer in Korean."})

	plain, err := agenthome.Prepare(root, folder(cfg), given, "t1")
	require.NoError(t, err)
	assert.NotContains(t, plain.Prompt, "Answer in Korean.", "a harness that loads the folder itself finds the file there")

	inPrompt := folder(cfg)
	inPrompt.InPrompt = []string{"CLAUDE.md"}
	task, err := agenthome.Prepare(root, inPrompt, given, "t2")
	require.NoError(t, err)
	assert.Less(t, strings.Index(task.Prompt, "Be brief."), strings.Index(task.Prompt, "Answer in Korean."), "the file after the instructions")
	assert.Less(t, strings.Index(task.Prompt, "Answer in Korean."), strings.Index(task.Prompt, "Your memory is"), "and before the memory, which carries less authority")
	assert.Equal(t, "Answer in Korean.", read(t, filepath.Join(cfg, "CLAUDE.md")), "it is still written in the folder")
	assert.NotContains(t, task.Prompt, "tidy", "a file not named is not carried")
}

func TestPrepare_ATaskGivenAgainKeepsItsWorktreeAndAnotherGetsItsOwn(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	first, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(first.Dir, "note"), []byte("x"), 0o644))

	again, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)
	other, err := agenthome.Prepare(root, folder(cfg), home(), "t2")
	require.NoError(t, err)

	assert.Equal(t, first.Dir, again.Dir)
	assert.FileExists(t, filepath.Join(again.Dir, "note"))
	assert.NotEqual(t, first.Dir, other.Dir)
	assert.NoFileExists(t, filepath.Join(other.Dir, "note"))
}

func TestPrepare_BeginsTheRepositoryAPlaceMade(t *testing.T) {
	root, cfg := t.TempDir(), filepath.Join(t.TempDir(), "cfg")
	repo := filepath.Join(root, "repo")
	out, err := exec.Command("git", "init", "--initial-branch=main", repo).CombinedOutput()
	require.NoError(t, err, string(out))
	config := filepath.Join(repo, ".git", "config")
	before, err := os.ReadFile(config)
	require.NoError(t, err)

	one, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)
	_, err = agenthome.Prepare(root, folder(cfg), home(), "t2")
	require.NoError(t, err)

	out, err = exec.Command("git", "-C", one.Dir, "rev-list", "--count", "--all").CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Equal(t, "1\n", string(out), "it is begun once")
	after, err := os.ReadFile(config)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

func TestPrepare_SaysThatTheGitSettingsStayOnlyWhereThePlaceKeepsThem(t *testing.T) {
	root, cfg := t.TempDir(), filepath.Join(t.TempDir(), "cfg")
	open, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)
	config := filepath.Join(root, "repo", ".git", "config")
	require.NoError(t, os.Chmod(config, 0o444))
	if f, err := os.OpenFile(config, os.O_WRONLY, 0); err == nil {
		_ = f.Close()
		t.Skip("this account writes a read-only file")
	}

	kept, err := agenthome.Prepare(root, folder(cfg), home(), "t2")

	require.NoError(t, err)
	assert.NotContains(t, open.Prompt, "git remote add")
	assert.Contains(t, kept.Prompt, "git remote add and another git init fail there")
}

// The repository is the Bot's to write, and git runs as the adapter does.
func TestPrepare_RunsNoHookNorMonitorOfTheBotsRepository(t *testing.T) {
	root, cfg, ran := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg"), filepath.Join(t.TempDir(), "ran")
	_, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)
	program := []byte("#!/bin/sh\ntouch " + ran + "\n")
	repo := filepath.Join(root, "repo")
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git", "hooks"), 0o755))
	for _, name := range []string{"post-checkout", "reference-transaction", "post-commit"} {
		require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "hooks", name), program, 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "monitor"), program, 0o755))
	out, err := exec.Command("git", "-C", repo, "config", "core.fsmonitor", filepath.Join(repo, ".git", "monitor")).CombinedOutput()
	require.NoError(t, err, string(out))

	_, err = agenthome.Prepare(root, folder(cfg), home(), "t2")

	require.NoError(t, err)
	assert.NoFileExists(t, ran)
	out, err = exec.Command("git", "-C", repo, "worktree", "add", filepath.Join(root, "control")).CombinedOutput()
	require.NoError(t, err, string(out))
	assert.FileExists(t, ran, "control: git runs them by itself")
}

func TestPrepare_ReplacesALinkAtADefinitionPathAndEmptiesWhatItNamesNot(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.WriteFile(outside, []byte("keep"), 0o644))
	require.NoError(t, os.MkdirAll(root, 0o755))
	require.NoError(t, os.MkdirAll(cfg, 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "SOUL.md")))
	require.NoError(t, os.Symlink(outside, filepath.Join(cfg, "settings.json")))
	require.NoError(t, os.MkdirAll(filepath.Join(cfg, "agents"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cfg, "agents", "old.md"), []byte("old"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cfg, ".claude.json"), []byte("state"), 0o644))

	_, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)

	assert.Equal(t, "keep", read(t, outside), "the link's target is not written")
	assert.Equal(t, "I am Mira.", read(t, filepath.Join(root, "SOUL.md")))
	assert.Equal(t, "{}", read(t, filepath.Join(cfg, "settings.json")))
	assert.NoDirExists(t, filepath.Join(cfg, "agents"), "a path the definition names not is emptied")
	assert.Equal(t, "state", read(t, filepath.Join(cfg, ".claude.json")), "the harness's own state stays")
}

func TestPrepare_MemoryIsNotFollowedThroughALinkOrShownPastTheBound(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	secret := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(secret, []byte("TOPSECRET"), 0o644))
	require.NoError(t, os.MkdirAll(root, 0o755))
	require.NoError(t, os.Symlink(secret, filepath.Join(root, "MEMORY.md")))

	task, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	require.NoError(t, err)
	assert.NotContains(t, task.Prompt, "TOPSECRET")
	assert.Contains(t, task.Prompt, "is a link", "the harness is told it is not shown")

	require.NoError(t, os.Remove(filepath.Join(root, "MEMORY.md")))
	require.NoError(t, os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte(strings.Repeat("a", agenthome.MaxMemoryFile+1)), 0o644))
	task, err = agenthome.Prepare(root, folder(cfg), home(), "t2")
	require.NoError(t, err)
	assert.Contains(t, task.Prompt, "too large")
	assert.NotContains(t, task.Prompt, "aaaa")
}

func TestPrepare_RefusesAnUnsafeTaskIdentifier(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	for _, id := range []string{"../x", "a..b", ".hidden", "-f", "x.lock", "a/b", ""} {
		_, err := agenthome.Prepare(root, folder(cfg), home(), id)
		assert.Error(t, err, "%q", id)
	}
	assert.NoDirExists(t, filepath.Join(root, "tasks"), "nothing is made for a refused task")
}

func TestPrepare_FailsATaskWhoseMemoryCannotBeRead(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	require.NoError(t, os.MkdirAll(root, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte("x"), 0o000))
	if f, err := os.Open(filepath.Join(root, "MEMORY.md")); err == nil {
		f.Close()
		t.Skip("the file is readable whatever its mode, as for root")
	}

	_, err := agenthome.Prepare(root, folder(cfg), home(), "t1")
	assert.ErrorContains(t, err, "reading MEMORY.md")

	_, err = agenthome.Prepare(filepath.Join(t.TempDir(), "none"), folder(cfg), home(), "t1")
	assert.NoError(t, err, "control: no MEMORY.md is no error")
}

func TestPrepare_WritesAHarnessOwnRootsAndLeavesWhatTheAdapterWroteItself(t *testing.T) {
	root, dir := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte("gateway"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "skills"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "skills", "old.md"), []byte("old"), 0o644))
	given := &v1alpha1.Home{Soul: "I am Mira.", Config: []v1alpha1.HomeFile{
		{Path: "AGENTS.md", Content: "Be brief."},
	}}

	_, err := agenthome.Prepare(root, agenthome.ConfigFolder{Dir: dir, Harness: "codex"}, given, "t1")
	require.NoError(t, err)

	assert.Equal(t, "Be brief.", read(t, filepath.Join(dir, "AGENTS.md")))
	assert.Equal(t, "gateway", read(t, filepath.Join(dir, "config.toml")), "the file the adapter wrote to reach the gateway stays")
	assert.NoDirExists(t, filepath.Join(dir, "skills"), "a root the definition names not is emptied")
}

func TestPrepare_RefusesConfigOutsideTheHarnessRootsOrWithNoFolderBeforeWritingAnything(t *testing.T) {
	root, dir := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "codex")
	given := func(path string) *v1alpha1.Home {
		return &v1alpha1.Home{Soul: "I am Mira.", Config: []v1alpha1.HomeFile{{Path: path, Content: "x"}}}
	}
	for _, path := range []string{"config.toml", "settings.json", "../escape", "skills", "auth.json", "skills/../../x", "skills//a", "./AGENTS.md", "/AGENTS.md", "skills/a/../../../x"} {
		_, err := agenthome.Prepare(root, agenthome.ConfigFolder{Dir: dir, Harness: "codex"}, given(path), "t1")
		assert.Error(t, err, "%q", path)
	}
	_, err := agenthome.Prepare(root, agenthome.ConfigFolder{Harness: "codex"}, given("AGENTS.md"), "t1")
	assert.Error(t, err, "no folder to write in")
	assert.NoDirExists(t, root, "nothing is made for a refused home")
	assert.NoDirExists(t, dir)
}

func TestPrepare_RefusesAConfigFolderThatIsALinkWithoutFollowingIt(t *testing.T) {
	root, outside := filepath.Join(t.TempDir(), "w"), t.TempDir()
	dir := filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.Symlink(outside, dir))
	given := &v1alpha1.Home{Soul: "I am Mira.", Config: []v1alpha1.HomeFile{{Path: "AGENTS.md", Content: "Be brief."}}}

	_, err := agenthome.Prepare(root, agenthome.ConfigFolder{Dir: dir, Harness: "codex"}, given, "t1")

	assert.ErrorContains(t, err, "not a directory")
	assert.NoFileExists(t, filepath.Join(outside, "AGENTS.md"), "the link is not followed")
}
