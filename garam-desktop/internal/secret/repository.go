package secret

import "context"

// Repository keeps the secrets and their sites, without the bots given
// them.
type Repository interface {
	// Add keeps s with its sites, or answers ErrTaken where its
	// identifier is held.
	Add(ctx context.Context, s Secret) error
	// Get answers the secret id with its sites, or ErrNotFound.
	Get(ctx context.Context, id string) (Secret, error)
	// List answers every secret with its sites, in identifier order.
	List(ctx context.Context) ([]Secret, error)
	// Change keeps s's name and sites in place of the ones the secret of
	// its identifier holds, or answers ErrNotFound.
	Change(ctx context.Context, s Secret) error
	// Remove forgets the secret id and its sites. One not kept is no
	// error.
	Remove(ctx context.Context, id string) error
	// KeptFromWorkers answers the bots whose switch "Give to workers
	// too" is off for the secret id.
	KeptFromWorkers(ctx context.Context, id string) ([]string, error)
	// SetForWorkers keeps that switch of bot for the secret id.
	SetForWorkers(ctx context.Context, id, bot string, on bool) error
}
