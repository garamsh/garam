package worker

import (
	"context"
	"errors"
	"time"
)

// ErrGone is a side Bot the daemon holds no longer.
var ErrGone = errors.New("the worker's bot is gone from this PC")

// Progress is how a message given to a side Bot stands.
type Progress struct {
	// Given says that the daemon holds the message, and Stopped that it
	// waits while its Bot is stopped.
	Given   bool
	Stopped bool
	// Ended is set once its task has ended, with what it said and, where
	// it failed, why.
	Ended  bool
	Result string
	Failed Why
	// Waits is WhySignIn or WhyUsageLimit where nothing runs in the side
	// Bot until that is over, with Until when a usage limit ends, zero
	// where that is not known.
	Waits Why
	Until time.Time
}

// Daemon is the part of the PC's daemon that runs the side Bots. Each
// turn is a message of its ID, and a turn's words are given as one
// message only: the daemon never frees an identifier (MSG-7).
type Daemon interface {
	// Memory answers the limit of all Bots' memory, in bytes.
	Memory(ctx context.Context) (uint64, error)
	// Declare writes the side Bot of w, stopping one of the name first.
	Declare(ctx context.Context, w Worker) error
	// Give has the side Bot hold the message id and run. A message it
	// holds already is no error: it is not changed (MSG-1), and one that
	// waits goes on.
	Give(ctx context.Context, sideBot, id, words string) error
	// Read answers how the message stands, ErrGone where the Bot is.
	Read(ctx context.Context, sideBot, id string) (Progress, error)
	// Suspend stops the side Bot for a turn that is to go on later. Its
	// message stays waiting (STOP-3, MSG-2, MSG-4) and goes on once it
	// is given again. A Bot that is gone is no error.
	Suspend(ctx context.Context, sideBot string) error
	// End stops the side Bot and has none of the messages ids run again,
	// whenever the Bot runs next: one it holds waiting ends (STEPS-4). A
	// message it was never given, and a Bot that is gone, are no error.
	End(ctx context.Context, sideBot string, ids []string) error
	// Delete removes the side Bot with its files, which cannot be taken
	// back. A Bot that is gone is no error.
	Delete(ctx context.Context, sideBot string) error
}
