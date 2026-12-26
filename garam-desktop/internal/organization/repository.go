package organization

import "context"

// Repository keeps the organizations of the signed-in account on this
// PC and the current one.
type Repository interface {
	// Add keeps each of records, added at its JoinedAt, renames one
	// already kept, and marks the list confirmed, in one step.
	Add(ctx context.Context, records []Record) error
	// Settle makes an organization current where none is and one is
	// kept: the one most recently chosen, else the first by name.
	Settle(ctx context.Context) error
	// Confirmed says the list was read for the account signed in now.
	Confirmed(ctx context.Context) (bool, error)
	// Unconfirm says the account may have changed since it was read.
	Unconfirm(ctx context.Context) error
	// Rename keeps name as the name of id. An id not joined is
	// ErrUnknown.
	Rename(ctx context.Context, id, name string) error
	// List answers every joined organization, in the order they were
	// joined.
	List(ctx context.Context) ([]Record, error)
	// SetRegistered keeps bots as the bots registered with id, in place
	// of those it was. An id not joined is ErrUnknown.
	SetRegistered(ctx context.Context, id string, bots []string) error
	// EndRegistered removes bot from the bots registered with id in one
	// statement, so a concurrent change of the others is not lost. A bot
	// not registered is left alone. An id not joined is ErrUnknown.
	EndRegistered(ctx context.Context, id, bot string) error
	// Leave forgets id, and makes this PC only current where id was.
	// An id not joined is ErrUnknown.
	Leave(ctx context.Context, id string) error
	// Current answers the current organization, empty for this PC
	// only.
	Current(ctx context.Context) (string, error)
	// SetCurrent makes id current, empty for none, and remembers it as
	// chosen. An id not joined is ErrUnknown.
	SetCurrent(ctx context.Context, id string) error
}
