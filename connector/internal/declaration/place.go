package declaration

import "context"

// Place is the daemon's objects. A refused write wraps ErrUnbound,
// ErrHeld, ErrInvalidObject, ErrNamespace or ErrChanged.
type Place interface {
	// Namespace is the one namespace the place holds.
	Namespace(ctx context.Context) (string, error)
	Objects(ctx context.Context) ([]Object, error)
	// Put creates kind/name where revision is empty, and otherwise
	// replaces that revision of it. It answers the Stamp of what was
	// written.
	Put(ctx context.Context, kind, name, revision string,
		object []byte) (string, error)
	// Delete deletes that revision of owner's kind/name. An object
	// already gone is deleted.
	Delete(ctx context.Context, owner, kind, name, revision string) error
}
