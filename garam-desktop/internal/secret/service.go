package secret

import (
	"context"
	"net/http"
	"time"
)

// sendTimeout bounds a request through the hub, from connecting to the
// last byte of the answer read.
const sendTimeout = time.Minute

// Service is the owner's secrets, the bots given each and the requests
// bots send with them.
type Service interface {
	// Add keeps a secret under the first identifier made from its name
	// that no other holds, its value in the keyring. It answers
	// ErrNoKeyring where no keyring answers, and keeps nothing. No
	// grant, and no grant request, left on its identifier by an earlier
	// secret passes to it. An HTTP secret is kept in the gateway too;
	// where the gateway does not take it, Add answers the secret it kept
	// with ErrGateway.
	Add(ctx context.Context, s NewSecret) (Secret, error)
	// List answers every secret, in identifier order, with its sites and
	// the bots given it, and never a value.
	List(ctx context.Context) ([]Secret, error)
	// Change renames the secret id, sets its sites, and puts a value
	// that is not empty in the keyring in place of the one it held. An
	// HTTP secret's sites and value are then put in the gateway; where
	// the gateway does not take them, Change answers the secret it
	// changed with ErrGateway.
	Change(ctx context.Context, id string, c Change) (Secret, error)
	// Remove forgets a secret, its value in the keyring, every grant of
	// it and every open grant request for it, and then has the gateway
	// forget it, answering ErrGateway where the gateway did not.
	Remove(ctx context.Context, id string) error
	// Give gives a bot the secret id. env is the environment variable
	// its code is given the value as, empty for a bot that uses the
	// secret only through the hub.
	Give(ctx context.Context, id, bot, env string) error
	// TakeBack takes the secret id back from a bot.
	TakeBack(ctx context.Context, id, bot string) error
	// Environment answers the variables the bot's code is given, each
	// the value of a secret given to it with a variable, read now: a
	// secret taken back or removed is in no answer after. It is held
	// only to give one message, and never kept. A use kept under a name
	// the harness reserves, from before the name was reserved, answers
	// ErrEnvRefused naming the variable and no value.
	Environment(ctx context.Context, bot string) (map[string]Value, error)
	// Bindings answers, by bot, what each bot's workspace binds where
	// the gateway puts its secrets in: a binding of every HTTP secret it
	// is granted and allowed, whose copy the gateway keeps (ADR-0296).
	Bindings(ctx context.Context) (map[string][]Binding, error)

	// Send sends r as bot. It asks the hub's permission check whether
	// the bot may use the secret, asking the owner for the grant it
	// lacks, sends r only to one of the secret's sites with the value
	// where r holds Placeholder, and answers what the site answered with
	// the value cut out. No error it answers holds the value.
	Send(ctx context.Context, bot string, r Request) (Response, error)

	// SyncGateway brings the gateway in step with the hub: every HTTP
	// secret in it with its sites and the value the keyring holds, and
	// no other.
	SyncGateway(ctx context.Context) error
}

type service struct {
	repository Repository
	keyring    Keyring
	grants     Grants
	requests   Requests
	gateway    Gateway
	// allowed says whether a bot granted a secret may use it now, the
	// organization's decision included; nil allows every bot granted it.
	allowed func(ctx context.Context, bot, id string) (bool, error)
	// standIns says whether a bot works where the gateway puts its
	// secrets in, so its variables carry stand-ins; nil says none does.
	standIns func(ctx context.Context, bot string) (bool, error)
	client   *http.Client
	// reserved says whether the bot's harness reserves a variable's name.
	reserved func(name string) bool
	// usage is the model usage the LLM gateway reported, nil where the
	// hub reads none.
	usage *Ledger
}

// NewService returns the Service over repository, with values in
// keyring, the bots given a secret in grants and their requests for one
// in requests, sending requests over transport. It follows no redirect,
// so a value goes to a site of the secret alone. A variable for which
// reserved answers true is refused when a bot is given a secret with it,
// and a use kept under one from before is shown refused and gives the
// bot no message: the hub's packages reach the bot's interfaces through
// place alone, so the wiring gives the harness's own list. Without
// reserved it builds nothing and answers ErrNoReserved, as a hub that
// could not tell a reserved name would give a bot any.
func NewService(
	repository Repository, keyring Keyring, grants Grants, requests Requests, transport http.RoundTripper,
	reserved func(name string) bool, opts ...Option,
) (Service, error) {
	if reserved == nil {
		return nil, ErrNoReserved
	}
	s := &service{
		repository: repository, keyring: keyring, grants: grants, requests: requests, reserved: reserved,
		gateway: noGateway{},
		client: &http.Client{
			Transport: transport,
			Timeout:   sendTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}
