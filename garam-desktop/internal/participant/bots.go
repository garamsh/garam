package participant

import "context"

// Declaration is the Bot a bot of the hub is declared as.
type Declaration struct {
	// Name is the participant's ID.
	Name string `json:"name"`
	// ID marks the Bot this declaration writes, whatever its owner
	// edits of it. A declaration kept by an earlier build has none.
	ID   string `json:"id,omitempty"`
	Role string `json:"role"`
	// Soul is the owner's SOUL, the Bot's persona.soul. A declaration
	// kept by an earlier build has none, and holds it in Instructions.
	Soul string `json:"soul,omitempty"`
	// Instructions are the memory note, the Bot's persona.instructions
	// (bot ADR 0074 decision 6).
	Instructions string `json:"instructions"`
	Harness      string `json:"harness"`
	// Model is the model the engine runs, empty for its own.
	Model string `json:"model,omitempty"`
	// WorkerModel is the model each task runs on, empty for Model.
	WorkerModel  string   `json:"workerModel,omitempty"`
	Internet     []string `json:"internet"`
	Size         string   `json:"size"`
	SessionFiles bool     `json:"sessionFiles"`
	// Sandboxed keeps the Bot out of a workspace with no sandbox.
	Sandboxed bool `json:"sandboxed,omitempty"`
	// Kind is where the Bot's work runs, which Size overrides where
	// both are named. Empty is the host sandbox.
	Kind WorkspaceKind `json:"kind,omitempty"`
}

// Bots declares the Bots that bots work as.
type Bots interface {
	// Declare writes a new Bot. A name already held is ErrTaken, and
	// nothing is written.
	Declare(ctx context.Context, d Declaration) error
	// Remove stops the Bot name at once and deletes it. A Bot not held
	// is removed already.
	Remove(ctx context.Context, name string) error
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
	// Kinds says, for each of WorkspaceKinds, whether the place can run
	// it.
	Kinds(ctx context.Context) ([]KindStatus, error)
	// SetKind has the Bot name work in a workspace of kind after its
	// current task, as SetHarness does. A Bot that works in it already
	// is left running. A kind the place cannot run is ErrKindNotReady,
	// and nothing is changed.
	SetKind(ctx context.Context, name string, kind WorkspaceKind) error
}
