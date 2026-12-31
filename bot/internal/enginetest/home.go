// Package enginetest is for the tests that start a real engine. An engine opens
// what its environment names as its home, its sessions and logins included, so
// each such test calls Home or HomeAt before it starts one.
package enginetest

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// folders are the variables that name where an engine keeps its own, each with
// the folder of the home it is given.
var folders = map[string]string{
	"HOME":              ".",
	"XDG_CONFIG_HOME":   ".config",
	"XDG_DATA_HOME":     ".local/share",
	"XDG_STATE_HOME":    ".local/state",
	"XDG_CACHE_HOME":    ".cache",
	"XDG_RUNTIME_DIR":   "run",
	"CODEX_HOME":        ".codex",
	"CLAUDE_CONFIG_DIR": ".claude",
}

// Home gives the test's engines a home of their own in a temporary folder, and
// answers it.
func Home(t testing.TB) string {
	t.Helper()
	home := t.TempDir()
	HomeAt(t, home)

	return home
}

// HomeAt is Home in a folder the caller has, such as one an engine was signed in
// to for the test. It fails the test where the folder is the person's.
func HomeAt(t testing.TB, home string) {
	t.Helper()
	person, err := user.Current()
	require.NoError(t, err)
	env, err := environment(home, person.HomeDir)
	require.NoError(t, err)
	for name, value := range env {
		if name != "HOME" && name != "CLAUDE_CONFIG_DIR" {
			require.NoError(t, os.MkdirAll(value, 0o700))
		}
		t.Setenv(name, value)
	}
	// The session bus reaches the person's keyring, and a library given no
	// address looks for it, so it is given one nothing listens at.
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(home, "run", "no-bus"))
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
}

// environment is what the variables are for home, refused where one of them
// would be the person's home or in it.
func environment(home, person string) (map[string]string, error) {
	if home == "" || person == "" {
		return nil, errors.New("the engines' home or the person's is not known")
	}
	person, err := resolved(person)
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	for name, under := range folders {
		value := filepath.Join(home, under)
		real, err := resolved(value)
		if err != nil {
			return nil, err
		}
		if rel, err := filepath.Rel(person, real); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			return nil, fmt.Errorf("%s would be %s, in the person's home %s: no engine is started there", name, value, person)
		}
		env[name] = value
	}

	return env, nil
}

// resolved is at with every link followed, as far as it is there.
func resolved(at string) (string, error) {
	at, err := filepath.Abs(at)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(at)
	if errors.Is(err, os.ErrNotExist) && filepath.Dir(at) != at {
		parent, err := resolved(filepath.Dir(at))
		return filepath.Join(parent, filepath.Base(at)), err
	}

	return real, err
}
