// Package keyring keeps connectors' tokens in the Secret Service
// keyring over D-Bus. Where no Secret Service answers it refuses; it
// never falls back to a file (ADR-0219 decision 16).
package keyring

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
	gokeyring "github.com/zalando/go-keyring"
	ss "github.com/zalando/go-keyring/secret_service"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// service is the Secret Service attribute every entry the hub keeps
// carries, beside the reference as its user.
const service = "garam-desktop"

// lockedError is the Secret Service error of a locked collection or
// item.
const lockedError = "org.freedesktop.Secret.Error.IsLocked"

// notUnlocked starts go-keyring's error for an unlock prompt the owner
// dismissed, which it answers with no type of its own.
const notUnlocked = "failed to unlock correct collection"

// Keyring is the connectors.Keyring over the Secret Service.
type Keyring struct{}

var _ connectors.Keyring = Keyring{}

// Available implements connectors.Keyring: it opens a session with the
// Secret Service and closes it, which asks for no unlocking.
func (Keyring) Available(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	svc, err := ss.NewSecretService()
	if err != nil {
		return fmt.Errorf("%w (%v)", connectors.ErrNoKeyring, err)
	}
	session, err := svc.OpenSession()
	if err != nil {
		return fmt.Errorf("%w (%v)", connectors.ErrNoKeyring, err)
	}
	if err := svc.Close(session); err != nil {
		return fmt.Errorf("%w (%v)", connectors.ErrNoKeyring, err)
	}
	return nil
}

// Get implements connectors.Keyring.
func (Keyring) Get(ctx context.Context, ref string) (connectors.Token, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	token, err := gokeyring.Get(service, ref)
	if errors.Is(err, gokeyring.ErrNotFound) {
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
	return refused("keep the token of "+ref, gokeyring.Set(service, ref, token))
}

// Delete implements connectors.Keyring.
func (Keyring) Delete(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := gokeyring.Delete(service, ref)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return nil
	}
	return refused("delete the token of "+ref, err)
}

// refused names what err says of the keyring: locked, unreachable or
// refusing.
func refused(what string, err error) error {
	if err == nil {
		return nil
	}
	var dbusErr dbus.Error
	if (errors.As(err, &dbusErr) && dbusErr.Name == lockedError) || strings.HasPrefix(err.Error(), notUnlocked) {
		return fmt.Errorf("%s: %w", what, connectors.ErrKeyringLocked)
	}
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" {
		return fmt.Errorf("%s: %w", what, connectors.ErrNoKeyring)
	}
	return fmt.Errorf("%s: %w (%v)", what, connectors.ErrKeyring, err)
}
