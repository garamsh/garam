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

func TestHome_LeadsToNoSessionOfThePersons(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/1000/bus")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")

	home := Home(t)

	assert.Equal(t, "unix:path="+filepath.Join(home, "run", "no-bus"), os.Getenv("DBUS_SESSION_BUS_ADDRESS"))
	assert.Empty(t, os.Getenv("DISPLAY"))
	assert.Empty(t, os.Getenv("WAYLAND_DISPLAY"))
}
