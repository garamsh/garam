package lookpath_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine/lookpath"
)

func TestFinder_FindsAProgramOnPATHAndNoOther(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	assert.False(t, lookpath.Finder{}.Find("sh"))

	t.Setenv("PATH", "/bin:/usr/bin")
	assert.True(t, lookpath.Finder{}.Find("sh"))
	assert.False(t, lookpath.Finder{}.Find("garam-no-such-engine"))
}

// A bot's workspace sees the system's folders alone, whatever the app's
// PATH holds.
func TestFinder_HoldsABotsProgramsToTheSystemsPaths(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "opencode"), []byte("#!/bin/sh\n"), 0o700))
	t.Setenv("PATH", dir)
	t.Setenv("HOME", t.TempDir())
	f := lookpath.Finder{}
	require.True(t, f.Find("opencode"))

	missing, named := f.Missing("opencode")

	assert.True(t, named)
	if _, err := os.Stat("/usr/bin/opencode"); err != nil {
		assert.Equal(t, []string{"opencode"}, missing)
	}
	assert.True(t, f.Elsewhere([]string{"opencode"}))
	_, named = f.Missing("antigravity")
	assert.False(t, named)
}

// The claude Claude Code's installer links counts with a PATH that does
// not hold its folder.
func TestFinder_FindsTheClaudeItsInstallerLinks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	bin := filepath.Join(home, ".local", "bin")
	require.NoError(t, os.MkdirAll(bin, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o700))

	missing, named := lookpath.Finder{}.Missing("claude-code")

	assert.True(t, named)
	assert.Empty(t, missing)
}
