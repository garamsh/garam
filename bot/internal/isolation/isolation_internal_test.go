package isolation

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	identity = "0b6f3c1e-8a2d-4f57-9c11-3d5a7e9b2c44"
	off      = `{"version":1,"isolation":"off"}`
)

// entries are Entries of a folder of the test's own, checked from that folder down and owned by the
// account the test runs as, which stands for root.
func entries(t *testing.T) (Entries, string) {
	t.Helper()
	top := t.TempDir()
	require.NoError(t, os.Chmod(top, 0o755))
	e := Entries{top: top, dir: filepath.Join(top, "isolation"), owner: uint32(os.Getuid()), user: 1000}
	folder := filepath.Join(e.dir, strconv.Itoa(e.user))
	require.NoError(t, os.MkdirAll(folder, 0o755))

	return e, filepath.Join(folder, identity)
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	require.NoError(t, os.Chmod(path, mode))
}

func TestOff_AnEntryThatSaysOffTurnsItsBotsIsolationOff(t *testing.T) {
	e, path := entries(t)
	write(t, path, off, 0o644)

	assert.True(t, e.Off(identity))
}

func TestOff_WhatItCannotReadOrDoesNotKnowLeavesTheBotIsolated(t *testing.T) {
	for name, content := range map[string]string{
		"a later version":  `{"version":2,"isolation":"off"}`,
		"no version":       `{"isolation":"off"}`,
		"another choice":   `{"version":1,"isolation":"on"}`,
		"an unknown field": `{"version":1,"isolation":"off","until":"x"}`,
		"a second value":   off + off,
		"no JSON":          "off",
		"nothing":          "",
		"too long":         off + strings.Repeat(" ", maxEntry),
	} {
		t.Run(name, func(t *testing.T) {
			e, path := entries(t)
			write(t, path, content, 0o644)

			assert.False(t, e.Off(identity))
		})
	}

	e, _ := entries(t)
	assert.False(t, e.Off(identity), "no entry")
}

func TestOff_AnEntryOrAFolderAboveItThatAnotherMayWriteIsNotTaken(t *testing.T) {
	for name, open := range map[string]func(e Entries, path string) string{
		"the entry":        func(_ Entries, path string) string { return path },
		"the person's":     func(_ Entries, path string) string { return filepath.Dir(path) },
		"the folder":       func(e Entries, _ string) string { return e.dir },
		"the folder above": func(e Entries, _ string) string { return e.top },
	} {
		for _, mode := range []os.FileMode{0o775, 0o757} {
			t.Run(name+" "+mode.String(), func(t *testing.T) {
				e, path := entries(t)
				write(t, path, off, 0o644)
				require.NoError(t, os.Chmod(open(e, path), mode))

				assert.False(t, e.Off(identity))
			})
		}
	}
}

func TestOff_AnEntryThatIsNotRootsIsNotTaken(t *testing.T) {
	e, path := entries(t)
	write(t, path, off, 0o644)
	e.owner++

	assert.False(t, e.Off(identity))
}

func TestOff_ALinkIsNotFollowed(t *testing.T) {
	e, path := entries(t)
	target := filepath.Join(e.top, "elsewhere")
	write(t, target, off, 0o644)
	require.NoError(t, os.Symlink(target, path))

	assert.False(t, e.Off(identity))
}

// A device or a pipe in an entry's place can say anything to each read of it.
func TestRootsAlone_TakesNothingButTheKindAskedFor(t *testing.T) {
	e, path := entries(t)
	require.NoError(t, syscall.Mkfifo(path, 0o600))

	assert.False(t, e.rootsAlone(path, 0))
	assert.True(t, e.rootsAlone(path, fs.ModeNamedPipe), "control: its owner and mode are taken")
}

func TestOff_OnlyAnIdentityNamesAnEntry(t *testing.T) {
	e, path := entries(t)
	write(t, filepath.Join(filepath.Dir(path), "ada"), off, 0o644)

	assert.False(t, e.Off("ada"))
	assert.False(t, e.Off("../"+strconv.Itoa(e.user)+"/ada"))
}

func TestNew_EntriesAreRootsBelowTheFixedFolder(t *testing.T) {
	assert.Equal(t, Entries{top: "/", dir: "/var/lib/garam/isolation", owner: 0, user: 1000}, New(1000))
}
