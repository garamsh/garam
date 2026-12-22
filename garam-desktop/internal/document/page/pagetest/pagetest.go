// Package pagetest holds the keychain stand-in the tests of the Cowork's
// sealed store use. It answers in the process and touches no keychain of
// the person running the tests.
package pagetest

import (
	"context"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// Keyring is a keychain in memory. Down makes it answer as a computer
// with no Secret Service does, and Shut as one whose keyring is locked
// and stays so.
type Keyring struct {
	Down bool
	Shut bool
	// Asked, where set, is called as a value is asked for, before any
	// answer: a test's stand for a keychain waiting on its owner.
	Asked func()

	mu     sync.Mutex
	values map[string]secret.Value
}

var _ secret.Keyring = (*Keyring)(nil)

// Available implements secret.Keyring.
func (k *Keyring) Available(context.Context) error {
	if k.Down {
		return secret.ErrNoKeyring
	}
	return nil
}

// Get implements secret.Keyring.
func (k *Keyring) Get(_ context.Context, ref string) (secret.Value, error) {
	if k.Asked != nil {
		k.Asked()
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.Shut {
		return "", secret.ErrKeyringLocked
	}
	v, ok := k.values[ref]
	if !ok {
		return "", secret.ErrValueGone
	}
	return v, nil
}

// Set implements secret.Keyring.
func (k *Keyring) Set(_ context.Context, ref string, value secret.Value) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.Shut {
		return secret.ErrKeyringLocked
	}
	if k.values == nil {
		k.values = map[string]secret.Value{}
	}
	k.values[ref] = value
	return nil
}

// Delete implements secret.Keyring.
func (k *Keyring) Delete(_ context.Context, ref string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.values, ref)
	return nil
}
