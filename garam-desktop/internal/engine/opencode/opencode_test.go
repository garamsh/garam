//go:build unix

package opencode_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine/opencode"
)

// install puts a program named opencode on PATH that runs script, and
// answers the file it writes its questions and environment to.
func install(t *testing.T, script string) (seen string) {
	t.Helper()
	dir := t.TempDir()
	seen = filepath.Join(dir, "seen")
	program := "#!/bin/sh\n{ echo \"asked $*\"; pwd; env; } >> '" + seen + "'\n" + script + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "opencode"), []byte(program), 0o755))
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return seen
}

func TestList_AsksEachReleaseOfOpencodeAsItTakesIt(t *testing.T) {
	const models = "echo opencode/big-pickle; echo 'opencode/one-free'"
	for name, script := range map[string]string{
		"release 2": `[ "$*" = "models --standalone" ] || exit 1; ` + models,
		"release 1": `[ "$*" = "models opencode --refresh" ] || { echo "opencode models [provider]" >&2; exit 1; }; echo "Models cache refreshed"; ` + models,
	} {
		t.Run(name, func(t *testing.T) {
			install(t, script)

			ids, err := opencode.Models{}.List(t.Context())

			require.NoError(t, err)
			assert.Equal(t, []string{"opencode/big-pickle", "opencode/one-free"}, ids)
		})
	}
}

func TestList_NamesTheModelsOfOpencodesMakersAlone(t *testing.T) {
	install(t, `echo anthropic/claude-opus-5-6; echo opencode/one-free; echo opencode/one-free; echo "opencode/ --flag"; echo "x opencode/y"`)

	ids, err := opencode.Models{}.List(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"opencode/one-free"}, ids)
}

func TestList_GivesOpencodeNoKeyAndNothingOfThePersons(t *testing.T) {
	t.Setenv("HOME", "/home/person")
	t.Setenv("XDG_DATA_HOME", "/home/person/data")
	t.Setenv("OPENCODE_API_KEY", "person-key")
	t.Setenv("ANTHROPIC_API_KEY", "person-key")
	seen := install(t, "echo opencode/one-free")

	_, err := opencode.Models{}.List(t.Context())

	require.NoError(t, err)
	raw, err := os.ReadFile(seen)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "HOME=")
	assert.NotContains(t, string(raw), "person")
	left, err := filepath.Glob(filepath.Join(os.TempDir(), "garam-opencode-*"))
	require.NoError(t, err)
	assert.Empty(t, left, "its home goes with it")
}

func TestList_IsAnErrorWhereOpencodeNamesNone(t *testing.T) {
	install(t, "exit 1")

	ids, err := opencode.Models{}.List(t.Context())

	assert.Error(t, err)
	assert.Empty(t, ids)
}
