package linuxsetup

import (
	"errors"
	"io/fs"
	"os"
)

// LoginState says whether garam's Linux goes on with the window closed,
// by starting at sign-in (ADR-0477 decision 27).
type LoginState string

// The states of the login item.
const (
	LoginOn  LoginState = "on"
	LoginOff LoginState = "off"
	// LoginBlocked is one that the person is to allow in the system's
	// settings.
	LoginBlocked LoginState = "blocked"
	// LoginNotSetUp is one that is chosen on and not registered, for
	// garam's Linux is not set up.
	LoginNotSetUp LoginState = "notSetUp"
)

// Item is the login item of the holder, which macOS keeps.
type Item interface {
	// Register has it start at sign-in, and macOS starts it at once. The
	// system may hold it back until the person allows it.
	Register() error
	// Unregister ends it where it runs, and is nil where it was not
	// registered.
	Unregister() error
	// Registered says whether it is, the held back one too.
	Registered() bool
	// Blocked says whether the person is to allow it.
	Blocked() bool
}

// Login is the person's choice of the login item. It is on until they
// turn it off.
type Login struct {
	Item Item
	// Off is the file that says that the person turned it off.
	Off string
}

// State is how it is now.
func (l *Login) State() LoginState {
	switch {
	case l.off():
		return LoginOff
	case l.Item.Blocked():
		return LoginBlocked
	case !l.Item.Registered():
		return LoginNotSetUp
	}
	return LoginOn
}

// A choice that cannot be looked at is not taken for the default.
func (l *Login) off() bool {
	_, err := os.Lstat(l.Off)
	return !errors.Is(err, fs.ErrNotExist)
}

// keep keeps the person's choice.
func (l *Login) keep(on bool) error {
	if !on {
		return os.WriteFile(l.Off, nil, 0o600)
	}
	if err := os.Remove(l.Off); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// follow has the system do as the person chose. Unregistering ends a
// holder, so the caller has none running.
func (l *Login) follow() error {
	if l.off() {
		return l.Item.Unregister()
	}
	return l.Item.Register()
}
