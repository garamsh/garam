package organization

import "context"

// Repository keeps the organizations this PC joined and the current
// one.
type Repository interface {
	// Join keeps r as joined at r.JoinedAt unless it is kept, renames
	// it to r.Name where it is, and makes it current, in one step.
	Join(ctx context.Context, r Record) error
	// List answers every joined organization, in the order they were
	// joined.
	List(ctx context.Context) ([]Record, error)
	// SetRepresentative keeps bot as the representative of id, empty
	// for the default. An id not joined is ErrUnknown.
	SetRepresentative(ctx context.Context, id, bot string) error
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
	// SetCurrent makes id current, empty for this PC only. An id not
	// joined is ErrUnknown.
	SetCurrent(ctx context.Context, id string) error
}
