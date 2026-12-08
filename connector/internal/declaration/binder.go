package declaration

import "context"

// Binder keeps the place's `garam` controller binding, without which
// the daemon admits no object of garam's.
type Binder interface {
	// Ensure is called before objects are written.
	Ensure(ctx context.Context) error
	// Delete removes the binding where the connector is no longer
	// registered, so the daemon stops answering the desktop app as
	// connected.
	Delete(ctx context.Context) error
}
