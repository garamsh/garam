package connectors

import "context"

// Repository keeps the connectors, without the bots given them.
type Repository interface {
	// Add keeps c, or answers ErrTaken where its identifier is held.
	Add(ctx context.Context, c Connector) error
	// Get answers the connector id, or ErrNotFound.
	Get(ctx context.Context, id string) (Connector, error)
	// List answers every connector in identifier order.
	List(ctx context.Context) ([]Connector, error)
	// Connected keeps the value that changes as a person signs in to the
	// connector id.
	Connected(ctx context.Context, id, connected string) error
	// Remove forgets the connector id. One not kept is no error.
	Remove(ctx context.Context, id string) error
}
