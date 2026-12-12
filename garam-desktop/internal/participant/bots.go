package participant

import "context"

// Declaration is the Bot a bot of the hub is declared as.
type Declaration struct {
	// Name is the participant's ID.
	Name string `json:"name"`
	// ID marks the Bot this declaration writes, whatever its owner
	// edits of it. A declaration kept by an earlier build has none.
	ID           string `json:"id,omitempty"`
	Role         string `json:"role"`
	Instructions string `json:"instructions"`
	Harness      string `json:"harness"`
	// Model is the model the engine runs, empty for its own.
	Model        string   `json:"model,omitempty"`
	Internet     []string `json:"internet"`
	Size         string   `json:"size"`
	SessionFiles bool     `json:"sessionFiles"`
}

// Bots declares the Bots that bots work as.
type Bots interface {
	// Declare writes a new Bot. A name already held is ErrTaken, and
	// nothing is written.
	Declare(ctx context.Context, d Declaration) error
	// Holds reports whether the Bot named d.Name is the one d wrote.
	// Where d has no ID, it is one defined as d is.
	Holds(ctx context.Context, d Declaration) (bool, error)
	// SetHarness has the Bot name run on harness after its current
	// task, adding to the hosts it may reach those of hosts it lacks.
	// Whatever else it declares is kept.
	SetHarness(ctx context.Context, name, harness string, hosts []string) error
	// SetModel has the Bot name run model, empty for its engine's own,
	// after its current task. Whatever else it declares is kept.
	SetModel(ctx context.Context, name, model string) error
}
