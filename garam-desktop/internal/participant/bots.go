package participant

import "context"

// Declaration is the Bot a bot of the hub is declared as.
type Declaration struct {
	// Name is the participant's ID.
	Name         string
	Role         string
	Instructions string
	Harness      string
	Internet     []string
	Size         string
	SessionFiles bool
}

// Bots declares the Bots that bots work as.
type Bots interface {
	// Declare writes a new Bot. A name already held is ErrTaken, and
	// nothing is written.
	Declare(ctx context.Context, d Declaration) error
}
