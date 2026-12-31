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
	// Waited answers everything that is kept as waiting or ended.
	Waited(ctx context.Context) ([]Waited, error)
	// KeepWaited keeps w, over what is kept under its ID.
	KeepWaited(ctx context.Context, w Waited) error
	// ForgetWaited drops what ended before t, with its marks.
	ForgetWaited(ctx context.Context, t time.Time) error
}
