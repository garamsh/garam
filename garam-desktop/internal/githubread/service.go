package githubread

import "context"

// Service is what the owner's picks and a bot's reads are served by.
type Service interface {
	Picks(ctx context.Context) ([]Pick, error)
	// Pick picks a repository or changes the apps trusted in it.
	Pick(ctx context.Context, p Pick) error
	// Drop takes a repository out of the picks.
	Drop(ctx context.Context, repository string) error
	// PullRequest and Issue answer q for bot, which is given the GitHub
	// connector and asks of a picked repository.
	PullRequest(ctx context.Context, bot string, q Query) (Answer, error)
	Issue(ctx context.Context, bot string, q Query) (Answer, error)
}
