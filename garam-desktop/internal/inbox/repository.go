package inbox

import (
	"context"
	"time"
)

// Mark is the reader's marks on one row of this PC.
type Mark struct {
	Read, Done bool
	// Later is zero where the row is not put off.
	Later time.Time
}

// Change is what a reader sets on rows: a field left nil stays, and a
// zero Later takes it back.
type Change struct {
	Read, Done *bool
	Later      *time.Time
}

// Repository keeps the marks of this PC's rows.
type Repository interface {
	// Marks answers the marks of every row that has one, by its ID.
	Marks(ctx context.Context) (map[string]Mark, error)
	// Set sets what c says on every row of ids, or on none.
	Set(ctx context.Context, ids []string, c Change) error
	// Start keeps the marks of each row that has none yet.
	Start(ctx context.Context, marks map[string]Mark) error
	// Drop forgets the marks of the rows ids.
	Drop(ctx context.Context, ids []string) error
}
