package handover

import (
	"context"

	"github.com/garamsh/garam/connector/internal/identity"
)

// Daemon is the daemon's registrations. A claim or report the
// registration no longer takes wraps ErrSettled.
type Daemon interface {
	List(ctx context.Context) ([]Registration, error)
	// Claim takes the token. It is called once for a registration,
	// whatever it answers (CLI-6).
	Claim(ctx context.Context, id string) (identity.RegistrationToken, error)
	Report(ctx context.Context, id string, outcome Outcome) error
}
