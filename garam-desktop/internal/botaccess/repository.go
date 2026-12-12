package botaccess

import (
	"context"
	"time"
)

// Repository keeps a bot's record and where telling its organization
// has got to.
type Repository interface {
	// Add keeps e.
	Add(ctx context.Context, e Entry) error
	// Fold counts one more open into the latest entry of bot by actor on
	// target that waits and was opened at or after since, and answers
	// whether there was one.
	Fold(ctx context.Context, bot, actor string, target Target, since time.Time) (bool, error)
	// Waiting answers the entries of bot the organization was not told
	// of, the oldest first, at most limit.
	Waiting(ctx context.Context, bot string, limit int) ([]Entry, error)
	// Bots answers the bots with an entry waiting, by identifier.
	Bots(ctx context.Context) ([]string, error)
	// LastTold answers when the latest entry of bot by actor on target
	// that was told was opened, and whether there is one.
	LastTold(ctx context.Context, bot, actor string, target Target) (time.Time, bool, error)
	// Settle marks the entry id as delivery at at.
	Settle(ctx context.Context, id string, delivery Delivery, at time.Time) error
	// SettleAll marks every entry of bot that waits as delivery at at.
	SettleAll(ctx context.Context, bot string, delivery Delivery, at time.Time) error
	// Record answers bot's entries, the newest first, at most limit.
	Record(ctx context.Context, bot string, limit int) ([]Entry, error)
	// Queue answers where telling bot's organization has got to, with
	// how many entries wait.
	Queue(ctx context.Context, bot string) (Queue, error)
	// Failed keeps that a send for bot failed, with its time, the time
	// of the next try and why. The first failure keeps its time as
	// since.
	Failed(ctx context.Context, bot string, at, next time.Time, reason string) error
	// Succeeded forgets the failures of bot.
	Succeeded(ctx context.Context, bot string) error
}
