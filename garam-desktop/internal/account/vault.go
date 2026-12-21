package account

import (
	"context"
	"errors"
	"os"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
)

// vaultRefPrefix starts the keyring reference the session's values are
// kept under, apart from the hub's secrets and the connectors' tokens.
const vaultRefPrefix = "desktop-session/"

// NewVault is where the app keeps its session and the device key it is
// bound to (ADR-0367 decision 4): the Secret Service keyring where ring
// answers, and the process's memory alone where none does, so the
// person signs in again at the next start. Nothing falls back to a
// file.
func NewVault(ctx context.Context, ring secret.Keyring) session.Vault {
	if ring.Available(ctx) != nil {
		return session.NewMemoryVault()
	}
	return keychainVault{ring: ring}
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
