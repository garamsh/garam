package connectors

import (
	"context"
	"sync"
)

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

	// SetAsks sets whether the bot given the connector id asks before
	// a call of it that is no certain read. A connector newly given
	// does not. It refuses as permission.Service.SetAsks does.
	SetAsks(ctx context.Context, id, bot string, asks bool) error
	// Asks answers whether that bot asks first.
	Asks(ctx context.Context, id, bot string) (bool, error)

	// GrantedToWorkers answers the connectors bot may pick for a worker:
	// each one it is given whose switch is on, without its bots.
	GrantedToWorkers(ctx context.Context, bot string) ([]Connector, error)
	// SetForWorkers sets the switch "Give to workers too" of the
	// connector id for bot, which is on as a bot is given the connector
	// and goes with that grant. It answers permission.ErrNotGiven for a
	// bot not given it.
	SetForWorkers(ctx context.Context, id, bot string, on bool) error
	// ConnectionsKeptFromWorkers answers the connections of its
	// organization whose switch is off for bot: every other is on.
	ConnectionsKeptFromWorkers(ctx context.Context, bot string) ([]string, error)
	// SetConnectionForWorkers sets that switch for a connection of bot's
	// organization, by its name. garam holds who has one, so no grant
	// here is asked for and the switch stays until it is set again.
	SetConnectionForWorkers(ctx context.Context, connection, bot string, on bool) error

	// Tools answers the tools of the connector id's server. Its token
	// is read from the keyring for the listing; one the server refuses
	// answers ErrSignInAgain.
	Tools(ctx context.Context, id string) ([]Tool, error)
	// Call calls one tool of the connector id's server, its token read
	// as Tools reads it. A tool that reports failing is a failed
	// Answer, not an error.
	Call(ctx context.Context, id string, c Call) (Answer, error)

	// WithToken makes call with the token of the connector id, read and
	// refreshed as Call does: call answers ErrSignInAgain where the
	// server refuses it. It is for what the hub reads of a provider
	// itself (ADR-0450 decision 22).
	WithToken(ctx context.Context, id string, call func(Token) error) error
	// StartSignIn starts signing the owner in to the provider of that
	// key and answers the code they enter at it. The hub then waits for
	// the sign-in on its own until it ends, and keeps the provider's
	// connector, with its tokens in the keyring, once the owner
	// approves it. A connector of that provider kept before keeps its
	// identifier and its grants, and takes the new tokens. A sign-in
	// already waiting for the same provider is cancelled. It answers
	// ErrNoKeyring where no keyring answers, and starts nothing.
	StartSignIn(ctx context.Context, provider string) (SignIn, error)
	// SignInProgress answers how far the sign-in id has come.
	SignInProgress(ctx context.Context, id string) (SignInProgress, error)
	// CancelSignIn stops waiting for the sign-in id.
	CancelSignIn(ctx context.Context, id string) error
}

type service struct {
	repository Repository
	keyring    Keyring
	grants     Grants
	requests   Requests
	client     Client
	authorizer Authorizer
	providers  []Provider
	// organizations tells a bot's organization, nil where none is told.
	organizations Organizations

	// mu guards signIns, the sign-ins started since the app started.
	mu      sync.Mutex
	signIns map[string]*signIn
	// refreshing lets one refresh run at a time, since a provider takes
	// a refresh token back once it is used.
	refreshing sync.Mutex
}

// NewService returns the Service over repository, with tokens in
// keyring, the bots given a connector in grants and their requests for
// one in requests, its server spoken to through client. The owner signs
// in to providers through authorizer.
func NewService(
	repository Repository, keyring Keyring, grants Grants, requests Requests, client Client,
	authorizer Authorizer, providers ...Provider,
) Service {
	return &service{
		repository: repository, keyring: keyring, grants: grants, requests: requests, client: client,
		authorizer: authorizer, providers: providers, signIns: map[string]*signIn{},
	}
}
