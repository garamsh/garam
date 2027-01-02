package linuxsetup

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// The account's programs that Windows starts at sign-in, and garam's
// name among them.
const (
	runKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	runName = "garam-linux"
	// approvedKey is where Windows keeps what the person turned off among
	// them, in Task Manager or in Settings: a value of the same name whose
	// first byte is odd for off.
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

// runItem is the Item of an app that is no package: a value of the
// account's Run key, which asks no administrator (ADR-0477 decision
// 27).
type runItem struct{ key, approved, command string }

// LoginItem is the sign-in start of the holder's program that lies in
// this app.
func LoginItem() (Item, error) {
	path, err := holderPath()
	if err != nil {
		return nil, err
	}
	return runItem{key: runKey, approved: approvedKey, command: `"` + path + `"`}, nil
}

// Register implements Item.
func (i runItem) Register() (err error) {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, i.key, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("have garam's Linux start at sign-in: %w", err)
	}
	defer func() { err = errors.Join(err, key.Close()) }()
	if err := key.SetStringValue(runName, i.command); err != nil {
		return fmt.Errorf("have garam's Linux start at sign-in: %w", err)
	}
	return nil
}

// Unregister implements Item. A holder that runs is ended by telling
// it, not here.
func (i runItem) Unregister() (err error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, i.key, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("have garam's Linux start at sign-in no more: %w", err)
	}
	defer func() { err = errors.Join(err, key.Close()) }()
	if err := key.DeleteValue(runName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("have garam's Linux start at sign-in no more: %w", err)
	}
	return nil
}

// Registered implements Item.
func (i runItem) Registered() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, i.key, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = key.Close() }()
	command, _, err := key.GetStringValue(runName)
	// One of another path is of an app that stands elsewhere.
	return err == nil && command == i.command
}

// Blocked implements Item: the person turned it off in Windows, which
// Register does not undo. One that is not read is not taken for off.
func (i runItem) Blocked() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, i.approved, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = key.Close() }()
	said, _, err := key.GetBinaryValue(runName)
	return err == nil && len(said) > 0 && said[0]&1 == 1
}
