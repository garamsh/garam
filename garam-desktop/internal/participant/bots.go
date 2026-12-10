package participant

import "context"

// Declaration is the Bot a bot of the hub is declared as.
type Declaration struct {
	// Name is the participant's ID.
	Name         string   `json:"name"`
	Role         string   `json:"role"`
	Instructions string   `json:"instructions"`
	Harness      string   `json:"harness"`
	Internet     []string `json:"internet"`
	Size         string   `json:"size"`
	SessionFiles bool     `json:"sessionFiles"`
}

// Bots declares the Bots that bots work as.
type Bots interface {
	// Declare writes a new Bot. A name already held is ErrTaken, and
	// nothing is written.
	Declare(ctx context.Context, d Declaration) error
	// Holds reports whether the Bot named d.Name is defined as d is.
	Holds(ctx context.Context, d Declaration) (bool, error)
}
