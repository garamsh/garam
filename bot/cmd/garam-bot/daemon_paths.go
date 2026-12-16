package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// The system daemon's folders, where the environment names no XDG_RUNTIME_DIR: a daemon that a
// system unit runs, such as a mvmd host's.
const (
	systemStateDir   = "/var/lib/garam-bot-daemon"
	systemRuntimeDir = "/run/garam-bot-daemon"
)

// daemonPaths are the daemon's default folders: what it keeps across a restart, and its sockets and
// runtime files.
type daemonPaths struct {
	state   string
	runtime string
}

// defaultDaemonPaths is where the daemon keeps its files when no flag names them. A PC's daemon is
// the signed-in person's own service (ADR 0100), whose environment names XDG_RUNTIME_DIR: its state
// is in $XDG_STATE_HOME/garam-bot ($HOME/.local/state/garam-bot where XDG_STATE_HOME is unset) and
// its sockets in $XDG_RUNTIME_DIR/garam-bot. Anywhere else, as for a system unit, they are the system
// folders.
func defaultDaemonPaths() daemonPaths {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		return daemonPaths{state: systemStateDir, runtime: systemRuntimeDir}
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return daemonPaths{state: systemStateDir, runtime: systemRuntimeDir}
		}
		state = filepath.Join(home, ".local", "state")
	}
	return daemonPaths{state: filepath.Join(state, v1alpha1.UserDir), runtime: filepath.Join(runtime, v1alpha1.UserDir)}
}

// ownStateDir makes the state folder, and any folder above it that is missing, the daemon's
// account's alone, and sets the state folder's mode to 0700 where it exists already: what the
// place keeps is no other account's to read (ADR 0100).
func ownStateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("make the state directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("read the state directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("the state directory %s is not a directory", dir)
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("make the state directory the daemon's alone: %w", err)
		}
	}
	return nil
}

// developerModeFromFile reports whether file exists, which turns developer mode on (ADR 0078). An
// empty name is no file.
func developerModeFromFile(file string) (bool, error) {
	if file == "" {
		return false, nil
	}
	_, err := os.Stat(file)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("read the developer mode file: %w", err)
	}
}
