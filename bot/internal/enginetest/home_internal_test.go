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

type tests func() int

func (f tests) Run() int { return f() }

// A package whose engine tests run beside each other has the environment
// changed once, before any of them.
func TestRun_GivesTheWholeRunAHomeOfItsOwnWhereAnEngineIsNamed(t *testing.T) {
	person := t.TempDir()
	for name, value := range map[string]string{
		"ENGINE": "/bin/false", "HOME": person, "DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/user/1000/bus", "DISPLAY": ":0",
		"XDG_CONFIG_HOME": "", "XDG_DATA_HOME": "", "XDG_STATE_HOME": "", "XDG_CACHE_HOME": "", "XDG_RUNTIME_DIR": "",
		"CODEX_HOME": "", "CLAUDE_CONFIG_DIR": "", "WAYLAND_DISPLAY": "wayland-0", "GOPATH": "", "GOCACHE": "", "GOENV": "",
	} {
		t.Setenv(name, value)
	}
	ran := false

	code := run(tests(func() int {
		ran = true
		home := os.Getenv("HOME")
		assert.NotEqual(t, person, home)
		assert.Equal(t, "unix:path="+filepath.Join(home, "run", "no-bus"), os.Getenv("DBUS_SESSION_BUS_ADDRESS"))
		assert.Equal(t, filepath.Join(home, ".codex"), os.Getenv("CODEX_HOME"))
		assert.Empty(t, os.Getenv("DISPLAY"))
		assert.Empty(t, os.Getenv("WAYLAND_DISPLAY"))
		assert.Equal(t, filepath.Join(person, "go"), os.Getenv("GOPATH"))
		return 0
	}), person, []string{"ENGINE"})

	assert.Zero(t, code)
	assert.True(t, ran)
}

func TestRun_RunsNoTestWhereTheHomeWouldBeInThePersons(t *testing.T) {
	person := t.TempDir()
	t.Setenv("ENGINE", "/bin/false")
	t.Setenv("TMPDIR", person)
	for _, name := range []string{"GOPATH", "GOCACHE", "GOENV"} {
		t.Setenv(name, filepath.Join(person, name))
	}
	ran := false

	code := run(tests(func() int { ran = true; return 0 }), person, []string{"ENGINE"})

	assert.Equal(t, 1, code)
	assert.False(t, ran)
}

func TestRun_LeavesTheEnvironmentWhereNoEngineIsNamed(t *testing.T) {
	t.Setenv("ENGINE", "")
	before := os.Getenv("HOME")

	code := run(tests(func() int { assert.Equal(t, before, os.Getenv("HOME")); return 0 }), before, []string{"ENGINE"})

	assert.Zero(t, code)
}
