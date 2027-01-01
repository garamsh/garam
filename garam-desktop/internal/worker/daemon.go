package worker

import "context"

// Daemon is the part of the PC's daemon that runs the side Bots.
type Daemon interface {
	// Stop ends what runs in the side Bot, which may be gone already.
	Stop(ctx context.Context, sideBot string) error
}
