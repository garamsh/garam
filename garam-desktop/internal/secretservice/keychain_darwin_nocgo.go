//go:build darwin && !cgo

package secretservice

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

// The Keychain is reached through cgo, which every macOS build of the
// app uses. A build without it, which the lint of another system's
// sources is, holds no keyring and refuses every value.

// ErrLocked is a Keychain the person did not let the app into.
var ErrLocked = errorx.New(errorx.KindUnavailable, "the Keychain is locked")

// Available answers ErrNoKeyring.
func Available() error { return ErrNoKeyring }

// Locked answers ErrNoKeyring.
func Locked() (bool, error) { return false, ErrNoKeyring }

// Unlock does nothing.
func Unlock(context.Context) error { return nil }

// Get answers ErrNoKeyring.
func Get(string) (string, error) { return "", ErrNoKeyring }

// Set answers ErrNoKeyring.
func Set(string, string) error { return ErrNoKeyring }

// Delete answers ErrNoKeyring.
func Delete(string) error { return ErrNoKeyring }
