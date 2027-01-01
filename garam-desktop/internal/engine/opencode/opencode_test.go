//go:build unix

package opencode_test

import (
	"errors"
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

	"github.com/garamsh/garam/garam-desktop/internal/engine/opencode"
)

// onPath asks the opencode install put on PATH.
func onPath() opencode.Models {
	return opencode.Models{Program: func() string {
		file, _ := exec.LookPath("opencode")
		return file
	}}
}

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

			ids, err := onPath().List(t.Context())

			require.NoError(t, err)
			assert.Equal(t, []string{"opencode/big-pickle", "opencode/one-free"}, ids)
		})
	}
}

func TestList_NamesTheModelsOfOpencodesMakersAlone(t *testing.T) {
	install(t, `echo anthropic/claude-opus-5-6; echo opencode/one-free; echo opencode/one-free; echo "opencode/ --flag"; echo "x opencode/y"`)

	ids, err := onPath().List(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"opencode/one-free"}, ids)
}

func TestList_GivesOpencodeNoKeyAndNothingOfThePersons(t *testing.T) {
	t.Setenv("HOME", "/home/person")
	t.Setenv("XDG_DATA_HOME", "/home/person/data")
	t.Setenv("OPENCODE_API_KEY", "person-key")
	t.Setenv("ANTHROPIC_API_KEY", "person-key")
	seen := install(t, "echo opencode/one-free")

	_, err := onPath().List(t.Context())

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

	ids, err := onPath().List(t.Context())

	assert.Error(t, err)
	assert.Empty(t, ids)
}

func TestList_EndsWhatOpencodeLeftRunning(t *testing.T) {
	left := filepath.Join(t.TempDir(), "left")
	install(t, "sleep 300 & echo $! > '"+left+"'; echo opencode/one-free")

	ids, err := onPath().List(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"opencode/one-free"}, ids)
	raw, err := os.ReadFile(left)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }, 5*time.Second, 10*time.Millisecond)
}

func TestList_ReadsNoEndlessAnswer(t *testing.T) {
	install(t, "echo opencode/one-free; yes")

	ids, err := onPath().List(t.Context())

	assert.Error(t, err)
	assert.Empty(t, ids)
}

// The app's PATH need not hold the folder of the opencode a bot runs.
func TestList_AsksTheProgramItIsNamedAndNoneWhereThereIsNone(t *testing.T) {
	seen := install(t, "echo opencode/one-free")
	file := filepath.Join(filepath.Dir(seen), "opencode")
	t.Setenv("PATH", "/usr/bin:/bin")

	ids, err := opencode.Models{Program: func() string { return file }}.List(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"opencode/one-free"}, ids)
	_, err = opencode.Models{Program: func() string { return "" }}.List(t.Context())
	assert.Error(t, err)
}
