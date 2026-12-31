package enginetest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvironment_RefusesThePersonsHome(t *testing.T) {
	person := t.TempDir()
	linked := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(person, linked))
	for name, home := range map[string]string{
		"the home itself": person, "a folder in it": filepath.Join(person, "tmp"), "a link to it": linked, "no home": "",
	} {
		t.Run(name, func(t *testing.T) {
			env, err := environment(home, person)

			require.Error(t, err)
			assert.Empty(t, env)
		})
	}
}

// A folder that only links one of the engines' own to the person's is refused too.
func TestEnvironment_RefusesAFolderThatLinksIntoThePersonsHome(t *testing.T) {
	person, home := t.TempDir(), t.TempDir()
	require.NoError(t, os.Symlink(person, filepath.Join(home, ".codex")))

	_, err := environment(home, person)

	require.ErrorContains(t, err, "CODEX_HOME")
}

func TestHome_NamesNoFolderOutsideItself(t *testing.T) {
	home := Home(t)

	for name := range folders {
		rel, err := filepath.Rel(home, os.Getenv(name))
		require.NoError(t, err)
		assert.True(t, filepath.IsLocal(rel), "%s is %s", name, os.Getenv(name))
	}
}
