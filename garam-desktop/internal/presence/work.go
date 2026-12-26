package presence

import "context"

// Task is what the hub knows of a bot's task in hand.
type Task struct {
	// Owners says the task is the owner's own, and no organization's.
	Owners bool
	// Waiting says it waits for a person's answer or permission.
	Waiting bool
}

// Work reads the task a bot has in hand.
type Work interface {
	InHand(ctx context.Context, bot string) (Task, error)
}
