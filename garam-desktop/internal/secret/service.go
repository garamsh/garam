package secret

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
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
	// Give gives a bot the secret id, which it then holds a stand-in of.
	// A secret of KindOther is ErrNoRoute.
	Give(ctx context.Context, id, bot string) error
	// GiveWhole is Give for an owner who is told where it failed: where
	// the grant could not be stored, or the keyring or the gateway did not
	// take it, a bot that did not hold the secret before is left without
	// it, so that it does not later run on a key the owner believes it
	// lacks.
	GiveWhole(ctx context.Context, id, bot string) error
	// Granting runs grant, a step that may grant a bot the secret id some
	// other way than Give, and brings the gateway in step as Give does.
	Granting(ctx context.Context, id string, grant func(context.Context) error) error
	// PickForWorker answers the secrets bot names for a worker it starts,
	// of those GrantedToWorkers answers, once each, in the order named:
	// what the worker's record keeps. A name of no HTTP secret bot is
	// given is ErrPickNotHeld, of one whose switch is off
	// ErrPickKeptFromWorkers, and of several ErrPickAmbiguous.
	PickForWorker(ctx context.Context, bot string, names []string) ([]Picked, error)
	// GrantedToWorkers answers the secrets bot may pick for a worker:
	// each HTTP secret it is given whose switch is on, without its uses.
	GrantedToWorkers(ctx context.Context, bot string) ([]Secret, error)
	// SetForWorkers sets the switch "Give to workers too" of the secret
	// id for bot, which is on as a bot is given the secret and goes with
	// that grant. It answers ErrNoSwitch for a secret that is no HTTP
	// one, and permission.ErrNotGiven for a bot not given it.
	SetForWorkers(ctx context.Context, id, bot string, on bool) error
	// TakeBack takes the secret id back from a bot.
	TakeBack(ctx context.Context, id, bot string) error
	// TakeAllBack takes back every secret a bot was given, as TakeBack
	// does one.
	TakeAllBack(ctx context.Context, bot string) error
	// ForgetGrants takes back in the hub every secret a bot was given and
	// asks no gateway: for a bot that goes with the disk its gateway's
	// copies are on.
	ForgetGrants(ctx context.Context, bot string) error
	// Bindings answers, by bot, what each bot's workspace binds where
	// the gateway puts its secrets in: a binding of every HTTP secret it
	// is granted and allowed, whose copy the gateway keeps (ADR-0296).
	Bindings(ctx context.Context) (map[string][]Binding, error)

	// Cloud answers the cloud the owner runs Claude Code on, as their
	// settings of it name one now, and whether the bots run on it.
	// Settings or a key that changed since the gateway was given the
	// key bring it in step.
	Cloud(ctx context.Context) (Cloud, error)
	// UseCloud has bots run on that cloud, in place of one they ran on
	// before. ErrNoCloud is settings that name none, and ErrCloudKey
	// one there is no key of.
	UseCloud(ctx context.Context, bots []string) error
	// GiveCloud has the bot run on the cloud the others do, and does
	// nothing where they run on none.
	GiveCloud(ctx context.Context, bot string) error
	// TakeCloud has the bot run on it no more.
	TakeCloud(ctx context.Context, bot string) error
	// LeaveCloud has every bot run on it no more.
	LeaveCloud(ctx context.Context) error

	// Send sends r as bot. It asks the hub's permission check whether
	// the bot may use the secret, asking the owner for the grant it
	// lacks, sends r only to one of the secret's sites with the value
	// where r holds Placeholder, and answers what the site answered with
	// the value cut out. No error it answers holds the value.
	Send(ctx context.Context, bot string, r Request) (Response, error)

	// SyncGateway brings the gateway in step with the hub: every HTTP
	// secret in it with its sites and the value the keyring holds, and
	// no other. It answers why each secret it left out is, with every
	// other one set.
	SyncGateway(ctx context.Context) error
	// FollowSides brings the gateway in step with the bots that do
	// errands now and the workers with a turn in hand: it is run before
	// such a turn, which does not begin where it fails, and after it. It
	// answers no error for a key that is left out: the place is told of
	// it, and runs no bot of it.
	FollowSides(ctx context.Context) error
	// FollowChats is FollowSides for a turn of a further chat, which a
	// worker that is lent nothing does not hold up.
	FollowChats(ctx context.Context) error
	// Spent answers the bots that used up the tokens a model key of
	// theirs has for the day, as far as the gateway's records were read.
	Spent(ctx context.Context) (map[string]bool, error)
	// HoldLimits takes the key of each bot that used up the tokens it has
	// for the day out of the gateway, and gives it back once the day is
	// over (ADR-0444). It does nothing where that is as it was.
	HoldLimits(ctx context.Context) error
	// DayLimits names the model keys of the bot that have a limit of
	// tokens a day, each with it, empty where none has. It changes with
	// the limits alone.
	DayLimits(ctx context.Context, bot string) (string, error)
	// ForgetDecisions forgets what the bots were allowed by their
	// organizations' decisions, those asked for now included, as at a
	// sign-in and a sign-out. The next SyncGateway, which GatewayBehind
	// then answers for, takes their copies out until they are allowed
	// anew.
	ForgetDecisions()
	// GatewayBehind reports whether another SyncGateway may give a bot
	// what the last did not, for a reason other than the keyring: the
	// last failed, the gateway did not answer, or a check did not allow a
	// bot a secret it was given, as one without its organization's
	// decision does not.
	GatewayBehind() bool
	// GatewayWaits reports whether the last SyncGateway is waiting for
	// a locked keyring to be unlocked.
	GatewayWaits() bool
}

type service struct {
	repository Repository
	keyring    Keyring
	grants     Grants
	requests   Requests
	gateway    Gateway
	// sides answers the workers there are, nil where none is lent to.
	sides Sides
	// step holds one change of the secrets, their values and grants, with
	// the sync after it, at a time, so that no sync marks as listed what
	// another step changes.
	step sync.Mutex
	// answers are what the permission check last said of each use, ended
	// the turn each was last taken back at, under its secret alone for
	// every bot's, and turn counts the asks and the ends. step guards them.
	answers map[use]answer
	ended   map[use]int
	turn    int
	// forgotten is the turn the organizations' decisions were last
	// forgotten at. step guards it.
	forgotten int
	// governed are the bots an organization decided for when their uses
	// were last asked about. step guards it.
	governed map[string]bool
	// given are the uses whose copy the gateway may hold: those of the
	// last table it was given, less those it dropped since. step guards it.
	given map[use]bool
	// leads are the bots of the workers and chats whose copy given may name. step
	// guards it.
	leads map[string]string
	// known is the bot of every worker, by its name, as sides last told,
	// nil where it has not yet. step guards it.
	known map[string]string
	// asked says that every use was asked about once since the start, and
	// since the organizations' decisions were last forgotten. step guards
	// it.
	asked bool
	// askLimit is askLimit.
	askLimit time.Duration
	// listed says that the last sync listed every bot's model keys, and
	// none was given since. step guards it.
	listed bool
	// unset are the secrets the gateway did not take at the last sync.
	unset atomic.Pointer[LeftOut]
	// behind is what GatewayBehind answers.
	behind atomic.Bool
	// waits is set while a locked keyring holds the gateway back.
	waits atomic.Bool
	// allowed says whether a bot granted a secret may use it now, the
	// organization's decision included; nil allows every bot granted it.
	allowed func(ctx context.Context, bot, id string) (bool, time.Time, error)
	// decides says whether an organization decides for bot too; nil says
	// that none does.
	decides func(ctx context.Context, bot string) (bool, error)
	// errands answers the bots that do errands by whose they are, nil
	// where none does.
	errands func(ctx context.Context) (map[string][]string, error)
	// chats answers the side Bots of chats by the bot each holds a chat
	// of, nil where none does.
	chats  func(ctx context.Context) (map[string][]string, error)
	now    func() time.Time
	client *http.Client
	// usage is the model usage the LLM gateway reported, nil where the
	// hub reads none.
	usage *Ledger
	// unfollowed is why the last sync did not reach its end, which a
	// worker that is lent nothing is not. step guards it.
	unfollowed error
	// cloud reads the owner's settings, nil where the hub reads none,
	// and cloudRead is what the last sync read of them. step guards the
	// latter.
	cloud     func() (*CloudSettings, error)
	cloudRead *CloudSettings
	// spent are the uses whose bot used up its key's tokens of the day,
	// with when that day ends, as the last sync held them. step guards it.
	spent map[use]time.Time
}

// NewService returns the Service over repository, with values in
// keyring, the bots given a secret in grants and their requests for one
// in requests, sending requests over transport. It follows no redirect,
// so a value goes to a site of the secret alone.
func NewService(
	repository Repository, keyring Keyring, grants Grants, requests Requests, transport http.RoundTripper,
	opts ...Option,
) Service {
	s := &service{
		repository: repository, keyring: keyring, grants: grants, requests: requests,
		gateway: noGateway{}, answers: map[use]answer{}, ended: map[use]int{},
		governed: map[string]bool{}, given: map[use]bool{}, leads: map[string]string{}, askLimit: askLimit, now: time.Now,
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
	return s
}
