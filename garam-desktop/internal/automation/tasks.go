package automation

import "context"

// Tasks reads what the hub's bots have yet to do.
type Tasks interface {
	// Requested says whether bot has a request from outside that has
	// not ended.
	Requested(ctx context.Context, bot string) (bool, error)
}
