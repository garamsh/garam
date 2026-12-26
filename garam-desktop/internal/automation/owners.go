package automation

import "context"

// Owners says what a webhook's bot can have done for it.
type Owners interface {
	// Unable answers why bot can have nothing done confined, empty
	// where it can.
	Unable(ctx context.Context, bot string) (string, error)
	// Record answers the GRN of the personal bot's record at garam,
	// declaring one where it has none.
	Record(ctx context.Context, bot string) (string, error)
}
