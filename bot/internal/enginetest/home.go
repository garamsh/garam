// Package enginetest is for the tests that start a real engine. An engine opens
// what its environment names as its home, its sessions and logins included, so
// each such test calls Home or HomeAt before it starts one, or its package runs
// its tests through Run.
package enginetest

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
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
	require.NoError(t, move(home, person.HomeDir, func(name, value string) error {
		t.Setenv(name, value)
		return nil
	}))
}

// Run is m.Run for the TestMain of a package whose engine tests run beside each
// other, where no test may change the environment. Where one of variables names
// an engine, the whole run has a home of its own, and no test runs where that
// would be in the person's.
func Run(m interface{ Run() int }, variables ...string) int {
	person, err := user.Current()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return run(m, person.HomeDir, variables)
}

func run(m interface{ Run() int }, person string, variables []string) int {
	if !slices.ContainsFunc(variables, func(name string) bool { return os.Getenv(name) != "" }) {
		return m.Run()
	}
	// Short, since sockets are made below it.
	home, err := os.MkdirTemp("", "engines")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(home) }()
	err = keepGoFolders()
	if err == nil {
		err = move(home, person, os.Setenv)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return m.Run()
}

// keepGoFolders names Go's own folders, which some tests build a program with
// and which would otherwise follow HOME.
func keepGoFolders() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	for name, value := range map[string]string{
		"GOPATH": filepath.Join(home, "go"), "GOCACHE": filepath.Join(cache, "go-build"), "GOENV": filepath.Join(config, "go", "env"),
	} {
		if os.Getenv(name) == "" {
			if err := os.Setenv(name, value); err != nil {
				return err
			}
		}
	}

	return nil
}

// move gives set the environment of an engine whose home is home, and nothing
// where that would be in the person's.
func move(home, person string, set func(name, value string) error) error {
	env, err := environment(home, person)
	if err != nil {
		return err
	}
	for name, value := range env {
		if name != "HOME" && name != "CLAUDE_CONFIG_DIR" {
			if err := os.MkdirAll(value, 0o700); err != nil {
				return err
			}
		}
	}
	// The session bus reaches the person's keyring, and a library given no
	// address looks for it, so it is given one nothing listens at.
	env["DBUS_SESSION_BUS_ADDRESS"] = "unix:path=" + filepath.Join(home, "run", "no-bus")
	env["DISPLAY"], env["WAYLAND_DISPLAY"] = "", ""
	for name, value := range env {
		if err := set(name, value); err != nil {
			return err
		}
	}

	return nil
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
