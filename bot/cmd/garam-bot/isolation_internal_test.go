package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type written struct {
	uid     int
	off, on []string
}

func (w *written) TurnOff(identities []string) error { w.off = identities; return nil }
func (w *written) TurnOn(identities []string) error  { w.on = identities; return nil }

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// asked runs one command and reports what it wrote and whether the old mode's file is left.
func asked(t *testing.T, off bool, vars map[string]string, args ...string) (*written, bool, error) {
	t.Helper()
	old := filepath.Join(t.TempDir(), "developer-mode")
	require.NoError(t, os.WriteFile(old, nil, 0o600))
	w := &written{}
	err := setIsolation(off, args, 0, env(vars), old, func(uid int) entries { w.uid = uid; return w })
	_, gone := os.Stat(old)

	return w, gone == nil, err
}

func TestSetIsolation_WritesForTheAccountThatAsked(t *testing.T) {
	w, left, err := asked(t, true, map[string]string{"PKEXEC_UID": "1000", "SUDO_UID": "1001"},
		"Ada=one", "봇 = 둘=two")

	require.NoError(t, err)
	assert.Equal(t, 1000, w.uid)
	assert.Equal(t, []string{"one", "two"}, w.off)
	assert.Nil(t, w.on)
	assert.False(t, left, "the old developer mode's file")
}

func TestSetIsolation_OnNamingNoneRemovesTheOldModesFile(t *testing.T) {
	w, left, err := asked(t, false, map[string]string{"SUDO_UID": "1001"})

	require.NoError(t, err)
	assert.Equal(t, 1001, w.uid)
	assert.Empty(t, w.off)
	assert.False(t, left)
}

func TestSetIsolation_RefusesAndTouchesNothing(t *testing.T) {
	person := map[string]string{"PKEXEC_UID": "1000"}
	tests := []struct {
		name string
		vars map[string]string
		args []string
	}{
		{"nobody named as asking", nil, []string{"Ada=one"}},
		{"root asking", map[string]string{"PKEXEC_UID": "0"}, []string{"Ada=one"}},
		{"no number", map[string]string{"PKEXEC_UID": "ada"}, []string{"Ada=one"}},
		{"no name", person, []string{"one"}},
		{"an empty name", person, []string{"=one"}},
		{"a name on two lines", person, []string{"Ada\nand no other=one"}},
		{"a name that turns the line around", person, []string{"Ada\u202e=one"}},
		{"a long name", person, []string{strings.Repeat("a", mostNameRune+1) + "=one"}},
		{"too many", person, slices.Repeat([]string{"Ada=one"}, mostBots+1)},
		{"a name that is no text", person, []string{"Ada\xff=one"}},
		{"the largest number, which is nobody", map[string]string{"PKEXEC_UID": "4294967295"}, []string{"Ada=one"}},
		{"nothing named", person, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, left, err := asked(t, true, tt.vars, tt.args...)

			require.Error(t, err)
			assert.Nil(t, w.off)
			assert.True(t, left)
		})
	}
}

func TestSetIsolation_RefusesACallerThatIsNotRoot(t *testing.T) {
	old := filepath.Join(t.TempDir(), "developer-mode")
	require.NoError(t, os.WriteFile(old, nil, 0o600))
	for _, off := range []bool{true, false} {
		w := &written{}

		err := setIsolation(off, []string{"Ada=one"}, 1000, env(map[string]string{"PKEXEC_UID": "1000"}), old,
			func(int) entries { return w })

		require.Error(t, err)
		assert.Equal(t, &written{}, w)
		assert.FileExists(t, old)
	}
}

func TestSetIsolation_OnTurnsNoNameAway(t *testing.T) {
	long := strings.Repeat("a", mostNameRune+1)

	w, _, err := asked(t, false, map[string]string{"PKEXEC_UID": "1000"},
		"--", "-h=one", "--help=two", long+"=three", "a\nb=four", "five")

	require.NoError(t, err)
	assert.Equal(t, []string{"one", "two", "three", "four", "five"}, w.on)
}

func TestSetIsolation_OnTurnsOnThoughTheOldModesFileStays(t *testing.T) {
	// A folder that is not empty is not removed.
	old := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(old, "in"), nil, 0o600))
	w := &written{}

	err := setIsolation(false, []string{"Ada=one"}, 0, env(map[string]string{"PKEXEC_UID": "1000"}), old,
		func(int) entries { return w })

	require.Error(t, err)
	assert.Equal(t, []string{"one"}, w.on)
}
