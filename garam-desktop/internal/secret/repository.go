package secret

import "context"

// Repository keeps the secrets and their sites, without the bots given
// them, and the environment variables of the bots whose code is given a
// value.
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
	// Remove forgets the secret id, its sites and its variables. One not
	// kept is no error.
	Remove(ctx context.Context, id string) error
	// SetVariable keeps env as the variable bot's code is given the
	// secret id as; an empty env forgets it.
	SetVariable(ctx context.Context, id, bot, env string) error
	// Variables answers the variable of each bot that has one for the
	// secret id.
	Variables(ctx context.Context, id string) (map[string]string, error)
}
