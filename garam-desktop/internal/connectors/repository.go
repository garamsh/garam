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
	// KeptFromWorkers answers the bots whose switch "Give to workers
	// too" is off for the connector id.
	KeptFromWorkers(ctx context.Context, id string) ([]string, error)
	// SetForWorkers keeps that switch of bot for the connector id.
	SetForWorkers(ctx context.Context, id, bot string, on bool) error
	// ConnectionsKeptFromWorkers answers the connections of its
	// organization whose switch is off for bot, in name order.
	ConnectionsKeptFromWorkers(ctx context.Context, bot string) ([]string, error)
	// SetConnectionForWorkers keeps that switch of bot for a connection.
	SetConnectionForWorkers(ctx context.Context, connection, bot string, on bool) error
}
