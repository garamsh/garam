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

// Repository keeps the marks of this PC's rows.
type Repository interface {
	// Marks answers the marks of every row that has one, by its ID.
	Marks(ctx context.Context) (map[string]Mark, error)
	// Keep keeps the marks of the row id.
	Keep(ctx context.Context, id string, m Mark) error
}
