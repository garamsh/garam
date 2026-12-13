package material

import "context"

// Repository keeps the records.
type Repository interface {
	// Add keeps r once: the same bot handling the same item of the same
	// organization again changes nothing.
	Add(ctx context.Context, r Record) error
	// Organizations answers the organizations of what bot handled,
	// sorted, each once.
	Organizations(ctx context.Context, bot string) ([]string, error)
	// Tagged answers the organization of each item of kind that any bot
	// handled, ordered by item and organization, each pair once.
	Tagged(ctx context.Context, kind Kind) ([]Tag, error)
}
