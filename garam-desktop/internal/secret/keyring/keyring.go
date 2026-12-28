// Package keyring keeps secrets' values in the system's own store
// (internal/secretservice), beside the connectors' tokens. Where no
// Secret Service answers on Linux it refuses; it never falls back to a
// file (ADR-0227). What Windows keeps is a file, its value locked with
// DPAPI for the account (ADR-0477).
package keyring

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
	"github.com/garamsh/garam/lib/errorx"
)

// Keyring is the secret.Keyring over internal/secretservice.
type Keyring struct{}

var _ secret.Keyring = Keyring{}

// Available implements secret.Keyring.
func (Keyring) Available(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return refused("reach the keyring", secretservice.Available())
}

// Unlock has the person unlock a locked keyring, for a step of theirs
// that needs it. It answers secret.ErrKeyringLocked where the keyring
// stays locked.
func (Keyring) Unlock(ctx context.Context) error {
	return refused("unlock the keyring", secretservice.Unlock(ctx))
}

// Get implements secret.Keyring.
func (Keyring) Get(ctx context.Context, ref string) (secret.Value, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	value, err := secretservice.Get(ref)
	if errors.Is(err, secretservice.ErrNotFound) {
		return "", errorx.Wrap(secret.ErrValueGone, "read the value of "+ref)
	}
	if err := refused("read the value of "+ref, err); err != nil {
		return "", err
	}
	return secret.Value(value), nil
}

// Set implements secret.Keyring.
func (Keyring) Set(ctx context.Context, ref string, value secret.Value) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return refused("keep the value of "+ref, secretservice.Set(ref, string(value)))
}

// Delete implements secret.Keyring.
func (Keyring) Delete(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := secretservice.Delete(ref)
	if errors.Is(err, secretservice.ErrNotFound) {
		return nil
	}
	return refused("delete the value of "+ref, err)
}

// refused names err as this package's caller knows it: locked,
// unreachable or refusing.
func refused(what string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, secretservice.ErrLocked):
		return errorx.Wrap(secret.ErrKeyringLocked, what)
	case errors.Is(err, secretservice.ErrUnreadable):
		return errorx.Wrap(secret.ErrUnreadable, what)
	case errors.Is(err, secretservice.ErrNoKeyring):
		return errorx.Wrap(secret.ErrNoKeyring, what)
	}
	return errorx.Wrap(secret.ErrKeyring, what+" ("+err.Error()+")")
}
