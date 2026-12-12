package registeredbot

import "context"

// Credentials keeps each registered bot's own credential, in the
// keyring and nowhere else.
type Credentials interface {
	// Set keeps token as registration's credential.
	Set(ctx context.Context, registration, token string) error
	// Get answers it, or ErrNoCredential.
	Get(ctx context.Context, registration string) (string, error)
	// Delete forgets it.
	Delete(ctx context.Context, registration string) error
}
