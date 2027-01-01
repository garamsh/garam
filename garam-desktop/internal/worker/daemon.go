package worker

import "context"

// Daemon is the part of the PC's daemon that runs the side Bots.
type Daemon interface {
	// End stops the side Bot and has none of the messages ids run again,
	// whenever the Bot runs next: one it holds waiting ends (STEPS-4). A
	// message it was never given, and a Bot that is gone, are no error.
	End(ctx context.Context, sideBot string, ids []string) error
}
