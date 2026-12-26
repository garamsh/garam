package outside

import (
	"context"
	"time"
)

// Repository keeps the confined Bots.
type Repository interface {
	// Bot answers the Bot of the message, and whether it has one.
	Bot(ctx context.Context, message string) (Record, bool, error)
	// Named answers the record of the Bot name, and whether there is one.
	Named(ctx context.Context, name string) (Record, bool, error)
	All(ctx context.Context) ([]Record, error)
	Add(ctx context.Context, r Record) error
	// Given keeps when the message's Bot was given it.
	Given(ctx context.Context, message string, at time.Time) error
	Remove(ctx context.Context, message string) error
}
