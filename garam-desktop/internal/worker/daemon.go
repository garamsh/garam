package worker

import (
	"context"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrGone is a side Bot the daemon does not hold.
var ErrGone = errorx.New(errorx.KindNotFound, "the PC holds no such worker's bot")

// Progress is how the message a turn gave stands at the daemon.
type Progress struct {
	// Given says the side Bot was given the message.
	Given bool
	Ended bool
	// Result is its last words, once it ended.
	Result string
	// Failed says why it ended without them.
	Failed Why
	// Waits is why the side Bot cannot go on, with when a usage limit
	// ends, and empty where it can.
	Waits Why
	Until time.Time
}

// Daemon is the PC's daemon as the workers use it.
type Daemon interface {
	// Memory answers the limit of all bots' memory together, 0 where
	// there is none.
	Memory(ctx context.Context) (uint64, error)
	// Declare writes the worker's side Bot after its lead as that is
	// now.
	Declare(ctx context.Context, w Worker) error
	// Give starts the side Bot on the message id, which it may have been
	// given before and not have ended.
	Give(ctx context.Context, sideBot, id, words string) error
	// Read answers how the message id stands, or ErrGone.
	Read(ctx context.Context, sideBot, id string) (Progress, error)
	// Stop stops the side Bot with every process of it. One that is gone
	// or stopped is no error.
	Stop(ctx context.Context, sideBot string) error
}
