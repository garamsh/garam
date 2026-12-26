package outside

import "context"

// Keys has the model keys of the owner's bots reach the confined Bots
// that do work for them.
type Keys interface {
	Follow(ctx context.Context) error
}
