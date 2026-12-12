package defaultcluster

import "context"

// Store keeps State where a restart finds it.
type Store interface {
	// Load answers the kept State, empty where none was kept.
	Load(ctx context.Context) (State, error)
	// Save keeps state whole.
	Save(ctx context.Context, state State) error
}
