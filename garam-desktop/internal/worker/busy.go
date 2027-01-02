package worker

import "context"

// Busy counts the PC's turns in hand that are no worker's: chats' and
// errands'.
type Busy interface {
	InHand(ctx context.Context) (int, error)
}
