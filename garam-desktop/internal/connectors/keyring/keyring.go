// Package keyring keeps connectors' tokens in the system's own store
// (internal/secretservice). Where no Secret Service answers on Linux it
// refuses; it never falls back to a file (ADR-0219 decision 16). What
// Windows keeps is a file, its value locked with DPAPI for the account
// (ADR-0477).
package keyring

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
)

// Keyring is the connectors.Keyring over internal/secretservice.
type Keyring struct{}

var _ connectors.Keyring = Keyring{}

// Available implements connectors.Keyring.
func (Keyring) Available(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return refused("reach the keyring", secretservice.Available())
}

// Get implements connectors.Keyring.
func (Keyring) Get(ctx context.Context, ref string) (connectors.Token, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	token, err := secretservice.Get(ref)
	if errors.Is(err, secretservice.ErrNotFound) {
		return "", fmt.Errorf("read the token of %s: %w", ref, connectors.ErrSignInAgain)
	}
	if err := refused("read the token of "+ref, err); err != nil {
		return "", err
	}
	return connectors.Token(token), nil
}

// Set implements connectors.Keyring.
func (Keyring) Set(ctx context.Context, ref, token string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return refused("keep the token of "+ref, secretservice.Set(ref, token))
}

// Delete implements connectors.Keyring.
func (Keyring) Delete(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := secretservice.Delete(ref)
	if errors.Is(err, secretservice.ErrNotFound) {
		return nil
	}
	return refused("delete the token of "+ref, err)
}

// refused names err as this package's caller knows it: locked,
// unreachable or refusing.
func refused(what string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, secretservice.ErrLocked):
		return fmt.Errorf("%s: %w", what, connectors.ErrKeyringLocked)
	case errors.Is(err, secretservice.ErrNoKeyring):
		return fmt.Errorf("%s: %w", what, connectors.ErrNoKeyring)
	}
	return fmt.Errorf("%s: %w (%v)", what, connectors.ErrKeyring, err)
}
