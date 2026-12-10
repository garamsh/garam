package connectors

import "context"

// Keyring keeps tokens in the Secret Service keyring. No
// implementation falls back to a file.
type Keyring interface {
	// Available answers ErrNoKeyring where no Secret Service answers.
	Available(ctx context.Context) error
	// Set keeps token under ref, in place of what ref held.
	Set(ctx context.Context, ref, token string) error
	// Delete forgets what ref holds. A ref holding nothing is no error.
	Delete(ctx context.Context, ref string) error
}
