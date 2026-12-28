// Package keyring keeps this PC's private keys as one of its owner's
// devices in the system's own store (internal/secretservice). Where no
// Secret Service answers on Linux it refuses; it never falls back to a
// file. What Windows keeps is a file, its value locked with DPAPI for
// the account (ADR-0477).
package keyring

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
	"github.com/garamsh/garam/lib/errorx"
)

// Keyring is the remote.Keyring over internal/secretservice.
type Keyring struct{}

var _ remote.Keyring = Keyring{}

// Available implements remote.Keyring.
func (Keyring) Available(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return refused("reach the keyring", secretservice.Available())
}

// Unlock implements remote.Keyring.
func (Keyring) Unlock(ctx context.Context) error {
	return refused("unlock the keyring", secretservice.Unlock(ctx))
}

// Get implements remote.Keyring.
func (Keyring) Get(ctx context.Context, ref string) (remote.Secret, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	value, err := secretservice.Get(ref)
	if err := refused("read "+ref, err); err != nil {
		return "", err
	}
	return remote.Secret(value), nil
}

// Set implements remote.Keyring.
func (Keyring) Set(ctx context.Context, ref string, value remote.Secret) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return refused("keep "+ref, secretservice.Set(ref, string(value)))
}

// Delete implements remote.Keyring.
func (Keyring) Delete(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := secretservice.Delete(ref)
	if errors.Is(err, secretservice.ErrNotFound) {
		return nil
	}
	return refused("delete "+ref, err)
}

// refused names err as this package's caller knows it.
func refused(what string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, secretservice.ErrNotFound):
		return errorx.Wrap(remote.ErrKeyGone, what)
	case errors.Is(err, secretservice.ErrLocked):
		return errorx.Wrap(remote.ErrKeyringLocked, what)
	case errors.Is(err, secretservice.ErrNoKeyring):
		return errorx.Wrap(remote.ErrNoKeyring, what)
	}
	return errorx.Wrap(remote.ErrKeyring, what+" ("+err.Error()+")")
}
