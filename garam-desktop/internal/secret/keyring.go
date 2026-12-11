package secret

import "context"

// Keyring keeps values in the Secret Service keyring. No implementation
// falls back to a file.
type Keyring interface {
	// Available answers ErrNoKeyring where no Secret Service answers.
	Available(ctx context.Context) error
	// Get answers the value ref holds, or ErrValueGone where it holds
	// none.
	Get(ctx context.Context, ref string) (Value, error)
	// Set keeps value under ref, in place of what ref held.
	Set(ctx context.Context, ref string, value Value) error
	// Delete forgets what ref holds. A ref holding nothing is no error.
	Delete(ctx context.Context, ref string) error
}
