package worker

import "context"

// Sides gives each side Bot what its turn in hand may use of its lead's,
// and takes it from those with none.
type Sides interface {
	Follow(ctx context.Context) error
}
