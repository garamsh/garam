// Package folders is the one place that says where the app keeps what is
// on this PC, on each system (ADR-0477). Linux follows the XDG base
// directory specification; macOS and Windows have folders of their own,
// and no XDG variable is read on either. What the app has written stays
// where it was put, so a change of a path here moves a person's data.
//
// Tests, and a person who must, move everything by the variable the
// system itself reads: HOME on Linux and macOS, LocalAppData on
// Windows, and on Linux each XDG variable.
package folders

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/garamsh/garam/lib/session"
)

// Env reads the environment and finds the home folder, which a caller
// takes from the process or a test states.
type Env struct {
	Getenv func(string) string
	Home   func() (string, error)
}

// app is the folder under a data folder that is the desktop app's.
var app = filepath.Join("garam", "desktop")

// Data is the folder of the hub's database, Cowork and what lies beside
// them.
func Data(env Env) (string, error) { return data(runtime.GOOS, env) }

// Credentials is the path of the sign-in's credentials file, which the
// session's library names and no release writes: the keyring holds the
// session.
func Credentials(env Env) (string, error) { return credentials(runtime.GOOS, env) }

// SessionLock is the file two instances of the app lock around a refresh
// of the session they share in the keyring.
func SessionLock(env Env) (string, error) { return sessionLock(runtime.GOOS, env) }

// Linux is where garam's Linux lies on a Mac or a Windows PC (ADR-0477).
type Linux struct {
	// Disks holds the disks of the work and of the logins.
	Disks string
	// Systems holds the systems that were brought, and nothing else: what
	// is left half done in it is removed.
	Systems string
	// Programs holds the images of garam's programs, and nothing else.
	Programs string
	// Bridge is where the app finds the Linux while it runs. Its sockets'
	// paths are held to 104 bytes by macOS, so it is short.
	Bridge string
	// Log is the file of the holder's log.
	Log string
}

// Why is the file in which a holder leaves why it ended.
func (l Linux) Why() string { return filepath.Join(l.Disks, "holder.why") }

// LoginOff is the file that says that the person turned off that the
// Linux starts at sign-in.
func (l Linux) LoginOff() string { return filepath.Join(l.Disks, "login.off") }

// Removing is the file that says that all of the Linux is being removed.
// It is there until the removal ended.
func (l Linux) Removing() string { return filepath.Join(l.Disks, "removing") }

// Full is the file that says that the Linux is off while the PC's disk
// is almost full. The holder keeps it.
func (l Linux) Full() string { return filepath.Join(l.Disks, "full") }

// Older is the file that says that the programs that garam's Linux runs
// are from before the app's. The holder keeps it.
func (l Linux) Older() string { return filepath.Join(l.Disks, "programs.older") }

// GaramsLinux is where garam's Linux lies.
func GaramsLinux(env Env) (Linux, error) { return garamsLinux(runtime.GOOS, env) }

func garamsLinux(goos string, env Env) (Linux, error) {
	switch goos {
	case "darwin":
	case "windows":
		return onWindows(env)
	default:
		return Linux{}, fmt.Errorf("garam's Linux is held on a Mac or a Windows PC alone: %w", errors.ErrUnsupported)
	}
	home, err := env.Home()
	if err != nil {
		return Linux{}, err
	}
	disks := filepath.Join(home, "Library", "Application Support", app, "linux")
	return Linux{
		Disks:    disks,
		Systems:  filepath.Join(disks, "systems"),
		Programs: filepath.Join(disks, "programs"),
		// Short for the name of a socket, which holds 103 bytes, and no
		// place that is cleaned while the sockets are in use.
		Bridge: filepath.Join(home, "Library", "Application Support", "garam", "bridge"),
		Log:    filepath.Join(home, "Library", "Logs", "garam", "linux-holder.log"),
	}, nil
}

// onWindows has the disks outside the app's data, which Windows empties as
// the app is removed.
func onWindows(env Env) (Linux, error) {
	home, err := env.Home()
	if err != nil {
		return Linux{}, err
	}
	if !filepath.IsAbs(home) {
		return Linux{}, fmt.Errorf("the home folder %q is not a whole path", home)
	}
	local, err := localAppData(env)()
	if err != nil {
		return Linux{}, err
	}
	brought := filepath.Join(local, "garam", "linux")
	return Linux{
		Disks:    filepath.Join(home, ".garam", "linux"),
		Systems:  filepath.Join(brought, "systems"),
		Programs: filepath.Join(brought, "programs"),
		Bridge:   filepath.Join(local, "garam", "bridge"),
		Log:      filepath.Join(local, "garam", "logs", "linux-holder.log"),
	}, nil
}

func data(goos string, env Env) (string, error) {
	switch goos {
	case "darwin":
		return under(env.Home, "Library", "Application Support", app)
	case "windows":
		return under(localAppData(env), app)
	}
	if base := env.Getenv("XDG_DATA_HOME"); filepath.IsAbs(base) {
		return filepath.Join(base, app), nil
	}
	return under(env.Home, ".local", "share", app)
}

func credentials(goos string, env Env) (string, error) {
	switch goos {
	case "darwin":
		return under(env.Home, "Library", "Application Support", "garam", "config", "credentials")
	case "windows":
		return under(localAppData(env), "garam", "config", "credentials")
	}
	config := env.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		home, err := env.Home()
		if err != nil {
			return "", err
		}
		config = filepath.Join(home, ".config")
	}
	return session.Path(config, "desktop")
}

func sessionLock(goos string, env Env) (string, error) {
	const name = "garam-desktop-session.lock"
	switch goos {
	case "darwin":
		return under(env.Home, "Library", "Caches", "garam", "run", name)
	case "windows":
		return under(localAppData(env), "garam", "run", name)
	}
	// $XDG_RUNTIME_DIR is the person's and cleared at logout.
	if run := env.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(run) {
		return filepath.Join(run, name), nil
	}
	file, err := credentials(goos, env)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(file), "session.lock"), nil
}

// localAppData is %LOCALAPPDATA%, which the account alone reads.
func localAppData(env Env) func() (string, error) {
	return func() (string, error) {
		dir := env.Getenv("LocalAppData")
		if !filepath.IsAbs(dir) {
			return "", errors.New("%LocalAppData% names no folder")
		}
		return dir, nil
	}
}

// under is elem under the folder base answers.
func under(base func() (string, error), elem ...string) (string, error) {
	dir, err := base()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{dir}, elem...)...), nil
}
