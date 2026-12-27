package remote

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrNotConfirmed is a step the person at this PC did not confirm:
	// the password was refused, or the question closed.
	ErrNotConfirmed = errorx.New(errorx.KindPermissionDenied, "the system's password was not confirmed")
	// ErrCannotConfirm is a PC that has nothing to ask the password with.
	ErrCannotConfirm = errorx.New(errorx.KindUnavailable, "this PC cannot ask for the system's password: polkit is missing")
)

// Confirmer asks the person for the system's password, since a PC's
// keyring does not ask by itself (ADR-0447 section 1.3).
type Confirmer interface {
	// Confirm returns nil only once the person at this PC confirmed act.
	Confirm(ctx context.Context, act Act) error
}
