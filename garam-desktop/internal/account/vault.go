package account

import (
	"context"
	"errors"
	"os"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
)

// vaultRefPrefix starts the keyring reference the session's values are
// kept under, apart from the hub's secrets and the connectors' tokens.
const vaultRefPrefix = "desktop-session/"

// sessionValue is the value the keyring is asked for to see whether it
// answers.
const sessionValue = "credentials"

// NewVault is where the app keeps its session and the device key it is
// bound to (ADR-0367 decision 4): the Secret Service keyring where ring
// answers, and the process's memory alone where none does, so the
// person signs in again at the next start. Nothing falls back to a
// file. A keyring that fails once the session is kept loses nothing:
// see resilientVault.
func NewVault(ctx context.Context, ring secret.Keyring) session.Vault {
	if ring.Available(ctx) != nil {
		return session.NewMemoryVault()
	}
	return &resilientVault{keyring: keychainVault{ring: ring}, memory: session.NewMemoryVault()}
}

// resilientVault is the keyring, with the process's memory behind it. A
// value the keyring refuses to keep stays in memory, newer than what
// the keyring holds, and each later call tries to hand it to the
// keyring again; so a refresh token already spent at the issuer is not
// lost to a keyring that went away, and the person is not signed out
// for it. A keyring that cannot be read answers as holding nothing for
// what memory does not hold, and the session goes on in memory. A
// locked one is answered as locked instead: what it holds is there, so
// nobody is signed out, and nothing is written over it.
type resilientVault struct {
	mu      sync.Mutex
	keyring keychainVault
	// memory holds the values the keyring has not taken.
	memory *session.MemoryVault
}

func (v *resilientVault) Get(name string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if held, err := v.memory.Get(name); err == nil {
		v.flush(name, held)
		return held, nil
	}
	value, err := v.keyring.Get(name)
	if errors.Is(err, secret.ErrKeyringLocked) {
		return nil, err
	}
	if err != nil && !errors.Is(err, session.ErrNoValue) {
		return nil, session.ErrNoValue
	}
	return value, err
}

func (v *resilientVault) Set(name string, value []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.keyring.Set(name, value); err != nil {
		return v.memory.Set(name, value)
	}
	return v.memory.Delete(name)
}

func (v *resilientVault) Delete(name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	// A keyring that did not delete still holds the value, so it is not
	// said forgotten.
	if err := v.keyring.Delete(name); err != nil {
		return err
	}
	return v.memory.Delete(name)
}

// Reachable fails where the keyring cannot be read, so what it holds
// can be neither seen nor deleted.
func (v *resilientVault) Reachable() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, err := v.keyring.Get(sessionValue)
	if errors.Is(err, session.ErrNoValue) {
		return nil
	}
	return err
}

// flush hands a value memory holds to the keyring and forgets the copy
// where the keyring takes it.
func (v *resilientVault) flush(name string, held []byte) {
	if v.keyring.Set(name, held) == nil {
		_ = v.memory.Delete(name)
	}
}

// keychainVault is the session.Vault over the Secret Service keyring.
type keychainVault struct {
	ring secret.Keyring
}

func (v keychainVault) Get(name string) ([]byte, error) {
	value, err := v.ring.Get(context.Background(), vaultRefPrefix+name)
	if errors.Is(err, secret.ErrValueGone) {
		return nil, session.ErrNoValue
	}
	if err != nil {
		return nil, errorx.Wrap(err, "read the session from the keyring")
	}
	return []byte(value), nil
}

func (v keychainVault) Set(name string, value []byte) error {
	return errorx.Wrap(v.ring.Set(context.Background(), vaultRefPrefix+name, secret.Value(value)),
		"keep the session in the keyring")
}

func (v keychainVault) Delete(name string) error {
	return errorx.Wrap(v.ring.Delete(context.Background(), vaultRefPrefix+name),
		"forget the session in the keyring")
}

// removeLegacyCredentials deletes the credentials file an earlier
// release kept the session in, and the lock beside it. Its session has
// no key, which the platform no longer takes, so it is neither read nor
// moved into the keyring: the person signs in again.
func removeLegacyCredentials(path string) error {
	for _, file := range []string{path, path + ".lock"} {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errorx.Wrap(err, "remove the credentials file of an earlier release")
		}
	}
	return nil
}
