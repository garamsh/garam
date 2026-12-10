package connectors

import "context"

// Service is the owner's connectors and the bots given each.
type Service interface {
	// Add keeps a connector under the first identifier made from its
	// name that no other holds, its token, where it has one, in the
	// keyring. It answers ErrNoKeyring where no keyring answers, token
	// or not, and keeps nothing.
	Add(ctx context.Context, c NewConnector) (Connector, error)
	// List answers every connector with the bots given it.
	List(ctx context.Context) ([]Connector, error)
	// Remove forgets a connector, its keyring entry and every grant of
	// it.
	Remove(ctx context.Context, id string) error
	// Give gives a bot a connector: its tool.call is then allowed.
	Give(ctx context.Context, id, bot string) error
	// TakeBack takes a connector back from a bot.
	TakeBack(ctx context.Context, id, bot string) error
}

type service struct {
	repository Repository
	keyring    Keyring
	grants     Grants
}

// NewService returns the Service over repository, with tokens in
// keyring and the bots given a connector in grants.
func NewService(repository Repository, keyring Keyring, grants Grants) Service {
	return &service{repository: repository, keyring: keyring, grants: grants}
}
