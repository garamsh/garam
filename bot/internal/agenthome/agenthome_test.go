//go:build linux

package agenthome_test

import (
	"os"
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

	task, err := agenthome.Prepare(root, cfg, home(), "t1")
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(root, "tasks", "t1"), task.Dir)
	assert.DirExists(t, task.Dir)
	assert.Equal(t, "I am Mira.", read(t, filepath.Join(root, "SOUL.md")))
	assert.Equal(t, "Be brief.", read(t, filepath.Join(root, "INSTRUCTIONS.md")))
	assert.Equal(t, "tidy", read(t, filepath.Join(cfg, "skills/tidy/SKILL.md")))
	assert.Equal(t, 0, strings.Index(task.Prompt, "I am Mira."), "the SOUL comes first")
	assert.Less(t, strings.Index(task.Prompt, "Be brief."), strings.Index(task.Prompt, "- likes tea"), "memory after instructions")
	assert.Contains(t, task.Prompt, filepath.Join(root, "memory"))
	assert.DirExists(t, filepath.Join(root, "memory"))
	assert.Contains(t, read(t, filepath.Join(root, "repo/.git/HEAD")), "main")
}

func TestPrepare_ATaskGivenAgainKeepsItsWorktreeAndAnotherGetsItsOwn(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	first, err := agenthome.Prepare(root, cfg, home(), "t1")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(first.Dir, "note"), []byte("x"), 0o644))

	again, err := agenthome.Prepare(root, cfg, home(), "t1")
	require.NoError(t, err)
	other, err := agenthome.Prepare(root, cfg, home(), "t2")
	require.NoError(t, err)

	assert.Equal(t, first.Dir, again.Dir)
	assert.FileExists(t, filepath.Join(again.Dir, "note"))
	assert.NotEqual(t, first.Dir, other.Dir)
	assert.NoFileExists(t, filepath.Join(other.Dir, "note"))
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

	_, err := agenthome.Prepare(root, cfg, home(), "t1")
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

	task, err := agenthome.Prepare(root, cfg, home(), "t1")
	require.NoError(t, err)
	assert.NotContains(t, task.Prompt, "TOPSECRET")
	assert.Contains(t, task.Prompt, "is a link", "the harness is told it is not shown")

	require.NoError(t, os.Remove(filepath.Join(root, "MEMORY.md")))
	require.NoError(t, os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte(strings.Repeat("a", agenthome.MaxMemoryFile+1)), 0o644))
	task, err = agenthome.Prepare(root, cfg, home(), "t2")
	require.NoError(t, err)
	assert.Contains(t, task.Prompt, "too large")
	assert.NotContains(t, task.Prompt, "aaaa")
}

func TestPrepare_RefusesAnUnsafeTaskIdentifier(t *testing.T) {
	root, cfg := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "cfg")
	for _, id := range []string{"../x", "a..b", ".hidden", "-f", "x.lock", "a/b", ""} {
		_, err := agenthome.Prepare(root, cfg, home(), id)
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

	_, err := agenthome.Prepare(root, cfg, home(), "t1")
	assert.ErrorContains(t, err, "reading MEMORY.md")

	_, err = agenthome.Prepare(filepath.Join(t.TempDir(), "none"), cfg, home(), "t1")
	assert.NoError(t, err, "control: no MEMORY.md is no error")
}
