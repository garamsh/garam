package botaccess

import (
	"context"
	"time"
)

// Repository keeps a bot's record.
type Repository interface {
	// Latest answers the latest entry of bot by actor on target, and
	// whether there is one.
	Latest(ctx context.Context, bot, actor string, target Target) (Entry, bool, error)
	// Add keeps e.
	Add(ctx context.Context, e Entry) error
	// Unsent answers the entries the organization was not told of, the
	// oldest first, at most limit.
	Unsent(ctx context.Context, limit int) ([]Entry, error)
	// Sent marks the entry id told at at.
	Sent(ctx context.Context, id string, at time.Time) error
	// Record answers bot's entries, the newest first, at most limit.
	Record(ctx context.Context, bot string, limit int) ([]Entry, error)
}
