package remote

import "context"

// Confirmer asks the person for the system's password, since a PC's
// keyring does not ask by itself (ADR-0447 section 1.3).
type Confirmer interface {
	// Confirm returns nil only once the person at this PC confirmed act.
	Confirm(ctx context.Context, act Act) error
}
