package message

import "context"

// Repository keeps messages and tasks.
type Repository interface {
	// Add keeps m, and a pending task of bot for it.
	Add(ctx context.Context, m Message, bot string) error
	// Conversation answers what the two said to each other, in order.
	Conversation(ctx context.Context, a, b string) ([]Entry, error)
	// Heads answers each bot's one task that has not ended: the given
	// one, or else the oldest pending one.
	Heads(ctx context.Context) ([]Task, error)
	// Given records that the daemon holds the task id.
	Given(ctx context.Context, id string) error
	// Finish ends the task id in state and keeps reply, where there is
	// one, in one step. It reports false, and keeps nothing, for a task
	// that had ended.
	Finish(ctx context.Context, id string, state TaskState, reply *Message) (bool, error)
	// Untaken answers the ended tasks whose result the daemon may hold.
	Untaken(ctx context.Context) ([]Task, error)
	// Taken records that the daemon holds the task id no longer.
	Taken(ctx context.Context, id string) error
}
