package botaccess

import "context"

// Tracer tells the organization a registered bot is in of an entry of
// its record, with the bot's delegated token.
type Tracer interface {
	// Trace sends e to the organization the bot is registered with.
	Trace(ctx context.Context, e Entry) error
}
