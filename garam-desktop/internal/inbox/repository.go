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

// Waited is what is kept of a thing that waited for the owner on this
// PC: no words of it, which may come from what is sealed.
type Waited struct {
	ID, Source, Kind, Of, Bot string
	At                        time.Time
	// Ended is when it was seen to wait no longer, zero while it does.
	Ended time.Time
}

// Repository keeps the marks of this PC's rows.
type Repository interface {
	// Marks answers the marks of every row that has one, by its ID.
	Marks(ctx context.Context) (map[string]Mark, error)
	// Keep keeps the marks of the row id.
	Keep(ctx context.Context, id string, m Mark) error
	// Waited answers everything that is kept as waiting or ended.
	Waited(ctx context.Context) ([]Waited, error)
	// KeepWaited keeps w, over what is kept under its ID.
	KeepWaited(ctx context.Context, w Waited) error
	// ForgetWaited drops what ended before t, with its marks.
	ForgetWaited(ctx context.Context, t time.Time) error
}
