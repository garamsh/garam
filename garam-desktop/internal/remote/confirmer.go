package remote

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrNotConfirmed is a step the person at this PC did not confirm:
	// the question was closed.
	ErrNotConfirmed = errorx.New(errorx.KindPermissionDenied, "the system's password was not confirmed")
	// ErrCannotConfirm is a PC that has nothing to ask the password with.
	ErrCannotConfirm = errorx.New(errorx.KindUnavailable, "this PC cannot ask for the system's password: polkit is missing")
	// ErrNotAsked is a question that ended without an answer that holds:
	// there is no window to ask in, or what was typed was not accepted.
	ErrNotAsked = errorx.New(errorx.KindPermissionDenied, "the system could not ask for the password, or did not accept it")
	// ErrAsAdministrator is an app run as the administrator, of which
	// the system asks no password.
	ErrAsAdministrator = errorx.New(errorx.KindPermissionDenied, "the app runs as the administrator, so the system asks for no password; start it as yourself")
)

// Confirmer asks the person for the system's password, since a PC's
// keyring does not ask by itself (ADR-0447 section 1.3).
type Confirmer interface {
	// Confirm returns nil only once the person at this PC confirmed act.
	Confirm(ctx context.Context, act Act) error
}
