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
)

// Item is the login item of the holder, which macOS keeps.
type Item interface {
	// Register has it start at sign-in. The system may then hold it back
	// until the person allows it.
	Register() error
	// Unregister is nil where it was not registered.
	Unregister() error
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
	}
	return LoginOn
}

// A choice that cannot be looked at is not taken for the default.
func (l *Login) off() bool {
	_, err := os.Lstat(l.Off)
	return !errors.Is(err, fs.ErrNotExist)
}

// Set keeps the person's choice and has the system follow it.
func (l *Login) Set(on bool) error {
	if !on {
		if err := os.WriteFile(l.Off, nil, 0o600); err != nil {
			return err
		}
		return l.Item.Unregister()
	}
	if err := os.Remove(l.Off); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return l.Item.Register()
}

// SetUp registers it unless the person turned it off.
func (l *Login) SetUp() error {
	if l.off() {
		return nil
	}
	return l.Item.Register()
}
