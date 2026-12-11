// Package keyring keeps secrets' values in the Secret Service keyring
// over D-Bus, beside the connectors' tokens. Where no Secret Service
// answers it refuses; it never falls back to a file (ADR-0227).
package keyring

import (
	"context"
	"errors"
	"strings"

	"github.com/godbus/dbus/v5"
	gokeyring "github.com/zalando/go-keyring"
	ss "github.com/zalando/go-keyring/secret_service"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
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

// Keyring is the secret.Keyring over the Secret Service.
type Keyring struct{}

var _ secret.Keyring = Keyring{}

// Available implements secret.Keyring: it opens a session with the
// Secret Service and closes it, which asks for no unlocking.
func (Keyring) Available(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	svc, err := ss.NewSecretService()
	if err != nil {
		return errorx.Wrap(secret.ErrNoKeyring, err.Error())
	}
	session, err := svc.OpenSession()
	if err != nil {
		return errorx.Wrap(secret.ErrNoKeyring, err.Error())
	}
	if err := svc.Close(session); err != nil {
		return errorx.Wrap(secret.ErrNoKeyring, err.Error())
	}
	return nil
}

// Get implements secret.Keyring.
func (Keyring) Get(ctx context.Context, ref string) (secret.Value, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	value, err := gokeyring.Get(service, ref)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return "", errorx.Wrap(secret.ErrValueGone, "read the value of "+ref)
	}
	if err := refused("read the value of "+ref, err, ""); err != nil {
		return "", err
	}
	return secret.Value(value), nil
}

// Set implements secret.Keyring.
func (Keyring) Set(ctx context.Context, ref string, value secret.Value) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return refused("keep the value of "+ref, gokeyring.Set(service, ref, string(value)), value)
}

// Delete implements secret.Keyring.
func (Keyring) Delete(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := gokeyring.Delete(service, ref)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return nil
	}
	return refused("delete the value of "+ref, err, "")
}

// refused names what err says of the keyring: locked, unreachable or
// refusing, with value, where it is given, cut out of err's text.
func refused(what string, err error, value secret.Value) error {
	if err == nil {
		return nil
	}
	var dbusErr dbus.Error
	if (errors.As(err, &dbusErr) && dbusErr.Name == lockedError) || strings.HasPrefix(err.Error(), notUnlocked) {
		return errorx.Wrap(secret.ErrKeyringLocked, what)
	}
	if errors.As(err, &dbusErr) && dbusErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" {
		return errorx.Wrap(secret.ErrNoKeyring, what)
	}
	text := err.Error()
	if value != "" {
		text = strings.ReplaceAll(text, string(value), "[secret]")
	}
	return errorx.Wrap(secret.ErrKeyring, what+" ("+text+")")
}
