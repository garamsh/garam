package declaration

import "context"

// Binder keeps the place's `garam` controller binding, without which
// the daemon admits no object of garam's.
type Binder interface {
	// Ensure is called before objects are written.
	Ensure(ctx context.Context) error
}
