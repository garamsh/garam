// Package stopped keeps the bots the app stopped to switch isolation and
// has yet to start again, so that an app that ends in between starts
// them later (ADR-0451 decision 21).
package stopped

import "context"

// Bot is a bot the app stopped.
type Bot struct {
	// Name is the bot's on this PC.
	Name string
	// Seat is the seat it fills, empty for a bot of none. A seat's bot is
	// started once no bot of the PC runs without isolation.
	Seat string
}

// Repository keeps them.
type Repository interface {
	// Keep adds bots, one already kept as it is given here.
	Keep(ctx context.Context, bots []Bot) error
	List(ctx context.Context) ([]Bot, error)
	// Forget drops the bot name, which may not be kept.
	Forget(ctx context.Context, name string) error
}
