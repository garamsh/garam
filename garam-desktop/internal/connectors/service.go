package connectors

import "context"

// Service is the owner's connectors, the bots given each and the tools
// of each.
type Service interface {
	// Add keeps a connector under the first identifier made from its
	// name that no other holds, its token, where it has one, in the
	// keyring. It answers ErrNoKeyring where no keyring answers, token
	// or not, and keeps nothing. No grant, and no grant request, left
	// on its identifier by an earlier connector passes to it.
	Add(ctx context.Context, c NewConnector) (Connector, error)
	// List answers every connector with the bots given it.
	List(ctx context.Context) ([]Connector, error)
	// Remove forgets a connector, its keyring entry, every grant of it
	// and every open grant request for it.
	Remove(ctx context.Context, id string) error
	// Give gives a bot a connector: its tool.call is then allowed.
	Give(ctx context.Context, id, bot string) error
	// TakeBack takes a connector back from a bot.
	TakeBack(ctx context.Context, id, bot string) error

	// Tools answers the tools of the connector id's server. Its token
	// is read from the keyring for the listing; one the server refuses
	// answers ErrSignInAgain.
	Tools(ctx context.Context, id string) ([]Tool, error)
	// Call calls one tool of the connector id's server, its token read
	// as Tools reads it. A tool that reports failing is a failed
	// Answer, not an error.
	Call(ctx context.Context, id string, c Call) (Answer, error)
}

type service struct {
	repository Repository
	keyring    Keyring
	grants     Grants
	requests   Requests
	client     Client
}

// NewService returns the Service over repository, with tokens in
// keyring, the bots given a connector in grants and their requests for
// one in requests, its server spoken to through client.
func NewService(repository Repository, keyring Keyring, grants Grants, requests Requests, client Client) Service {
	return &service{repository: repository, keyring: keyring, grants: grants, requests: requests, client: client}
}
