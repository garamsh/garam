package identity

import "context"

// Store keeps the State where only the connector's account reads it.
type Store interface {
	// Load answers the stored State, the zero State where none is.
	Load(ctx context.Context) (State, error)
	// Save replaces the stored State, wholly or not at all.
	Save(ctx context.Context, state State) error
}
