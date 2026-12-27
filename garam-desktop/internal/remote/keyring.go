package remote

import (
	"context"
	"log/slog"
)

// Secret is a private key as the keyring keeps it. It prints as [secret],
// so an error or a log formatted from it holds none.
type Secret string

// String implements fmt.Stringer.
func (Secret) String() string { return "[secret]" }

// GoString implements fmt.GoStringer.
func (Secret) GoString() string { return "[secret]" }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue("[secret]") }

// MarshalText implements encoding.TextMarshaler, for a value that would
// be written as JSON.
func (Secret) MarshalText() ([]byte, error) { return []byte("[secret]"), nil }

// Keyring keeps this PC's private keys. No implementation falls back to
// a file.
type Keyring interface {
	// Available answers ErrNoKeyring where no keyring answers.
	Available(ctx context.Context) error
	// Unlock has the person unlock a locked keyring, for a step of
	// theirs. It answers ErrKeyringLocked where it stays locked.
	Unlock(ctx context.Context) error
	// Get answers what ref holds, or ErrKeyGone where it holds nothing.
	Get(ctx context.Context, ref string) (Secret, error)
	// Set keeps value under ref, in place of what ref held.
	Set(ctx context.Context, ref string, value Secret) error
	// Delete forgets what ref holds. A ref holding nothing is no error.
	Delete(ctx context.Context, ref string) error
}
