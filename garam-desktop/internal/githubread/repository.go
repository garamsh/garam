package githubread

import "context"

// Repository keeps the repositories the owner picked.
type Repository interface {
	// Picks answers them in the order of their names.
	Picks(ctx context.Context) ([]Pick, error)
	// Put picks p, in place of a pick of the same name in any case.
	Put(ctx context.Context, p Pick) error
	// Delete drops the pick of repository, where there is one.
	Delete(ctx context.Context, repository string) error
	// Own answers the commit bot left its own branch of the repository of
	// GitHub's number id at, and the one it last set out to push there
	// without hearing of the end. Both are empty for a branch that is not
	// its own.
	Own(ctx context.Context, bot string, id int64, branch string) (left, pushing string, err error)
	// SetOwn keeps those commits.
	SetOwn(ctx context.Context, bot string, id int64, branch, left, pushing string) error
}
