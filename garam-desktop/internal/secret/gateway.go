package secret

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Gateway is the PC's egress gateway, sluice run on its own as the
// owner's process (bot ADR 0096 decision 5), where the hub keeps, beside
// the keyring, a copy of the value of each HTTP secret and model key
// given to a bot: an HTTP secret with its sites, which the gateway puts
// in the bot's requests to them, and a model key with its LLM settings,
// which the gateway's LLM listener puts in the bot's model requests. A
// secret of another kind never reaches it, as it is no HTTP value.
type Gateway interface {
	// Ready reports whether the gateway runs now. The hub asks nothing
	// more of one that does not, so a PC without the gateway takes the
	// same steps as before it was added. One that runs and does not
	// answer is an error, as it may hold a secret still.
	Ready(ctx context.Context) (bool, error)
	// Set gives the gateway every copy it keeps, in place of all it kept
	// before: the gateway's table is set whole, so a copy left out is
	// forgotten. A copy the gateway does not take is left out, and
	// answered with why; a model key's is told to the daemon as
	// MissingRefused. The error is nil where every other copy is set.
	// sides are the bots that work for another, its errands and workers,
	// by whose they are: each reaches its model as that bot does, with
	// its model keys and as its use of them. Any other secret a side has
	// is a copy of its own among copies.
	Set(ctx context.Context, copies []Copy, sides map[string][]string) (LeftOut, error)
	// SetUnlisted is Set that leaves the lists of model keys unmarked, for
	// sides that are not all told of.
	SetUnlisted(ctx context.Context, copies []Copy, sides map[string][]string) (LeftOut, error)
	// Drop takes the copy of the secret id for bot out of those Set was
	// last given, and leaves the others as they are. It is false where the
	// gateway does not run and so holds none, and where Set was given none
	// yet: every copy an app before this one gave is then forgotten, until
	// the next Set. An error says that a gateway may hold the copy still.
	Drop(ctx context.Context, id, bot string) (bool, error)
	// Pause has the copies Set was last given that spent names, by their
	// GatewayName, be paused until the time it says, and no other. It needs
	// no value of the hub's. It does nothing where Set was given none yet or
	// the gateway does not run.
	Pause(ctx context.Context, spent map[string]time.Time) error
	// Leave leaves a gateway that took no table of Set's yet the copies an
	// app before this one gave it, where each is one of names, a
	// GatewayName each, or is paused until the time spent has for it. Where
	// one is neither, every copy is forgotten.
	Leave(ctx context.Context, names []string, spent map[string]time.Time) error
	// UnlistModelKeys records that what each bot was given a model key
	// for is not known, until the next Set or HoldNoModelKeys: the PC's
	// daemon then runs no bot that may have one on the owner's login.
	UnlistModelKeys(ctx context.Context) error
	// HoldNoModelKeys records, for a gateway that is not ready, that no
	// bot was given a model key, so the PC's daemon, which waits to be
	// told of every bot's, runs them on the owner's login.
	HoldNoModelKeys(ctx context.Context) error
}

// LeftOut is why the gateway holds no copy of a secret for a bot given
// it, by the secret's identifier. No message holds a value.
type LeftOut map[string]error

// Add adds err to why the secret id is left out, once for several bots.
func (l LeftOut) Add(id string, err error) {
	if was := l[id]; was != nil {
		if was.Error() == err.Error() {
			return
		}
		err = errors.Join(was, err)
	}
	l[id] = err
}

// err is the whole of l as one error, in identifier order.
func (l LeftOut) err() error {
	var all []error
	for _, id := range slices.Sorted(maps.Keys(l)) {
		all = append(all, l[id])
	}
	if len(all) == 1 {
		return all[0]
	}
	return errors.Join(all...)
}

// Copy is one secret's value as the gateway keeps it for one bot.
type Copy struct {
	Bot     string
	Binding Binding
	Value   Value
	// LLM is a model key's LLM settings, nil for an HTTP secret.
	LLM *LLM
	// SpentUntil is when the day ends whose tokens the bot used up of a
	// model key, and zero where it has some left. The gateway puts the key
	// in for none of its requests until then, and answers why. The daemon is
	// told of the key as before, so that the bot runs on.
	SpentUntil time.Time
	// Missing says why the bot has no use of a model key it was given,
	// and is empty for a copy the gateway puts in. Such a copy has no
	// Value and no LLM: the gateway is given it only to tell the daemon,
	// which runs the bot on no login in the key's place.
	Missing Missing
}

// Missing is why a bot has no use of a model key it was given.
type Missing string

const (
	// MissingValue is a key whose value the keyring no longer holds.
	MissingValue Missing = "value"
	// MissingRefused is a key that names no model, or that the bot is
	// not allowed now.
	MissingRefused Missing = "refused"
)

// LLM is what the LLM gateway holds a model key's copy to beside its
// value (mvmd ADR 0111): the model API, which says the header the key
// goes in, and the models a request may name.
type LLM struct {
	Provider      Provider
	AllowedModels []string
	// BasePath is the path on the key's host below which the model API is,
	// empty for one at the root.
	BasePath string
	// Runs are the models the bot's engine is to run, the first where the
	// bot's own is none of them, and nil where it runs the bot's own.
	Runs []string
	// Direct is set for a cloud whose engine asks it in the cloud's own
	// form, which the gateway's LLM listener does not speak. The
	// gateway puts such a key in the bot's requests to the cloud's
	// host, as an HTTP secret, and holds them to no list of models and
	// to no limit.
	Direct *Direct
}

// Direct is how a bot's engine asks a cloud itself.
type Direct struct {
	// API is ProviderBedrock or ProviderVertex, whose form the engine
	// speaks.
	API Provider
	// BaseURL is where the engine's requests go, and PathPrefix the
	// path below which alone the key is put in.
	BaseURL    string
	PathPrefix string
	Region     string
	// Project is empty for Bedrock.
	Project string
}

// ErrNoModels is a model key kept from before a key had to name its
// models, which the gateway's LLM listener does not take: the hub keeps
// no copy of it, and no bot reaches its model with it until the owner
// names the models it allows.
var ErrNoModels = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.no_models",
	"the model key allows no named model, and the egress gateway takes a key only for the models it names; name them", nil)

// ErrGateway is a secret the hub keeps in the keyring and the gateway
// did not take, or did not forget. The hub tries again when it next
// brings the gateway in step (Service.SyncGateway). No message it
// carries holds the value.
var ErrGateway = errorx.NewWithCode(errorx.KindUnavailable, "secret.gateway_refused",
	"the secret is kept in the keyring, and the egress gateway did not take the change", nil)

// Option sets what NewService is not given positionally.
type Option func(*service)

// WithGateway keeps each HTTP secret in gateway too. Without it the hub
// has no gateway.
func WithGateway(gateway Gateway) Option {
	return func(s *service) { s.gateway = gateway }
}

// noGateway is the Gateway of a PC without one.
type noGateway struct{}

func (noGateway) Ready(context.Context) (bool, error)                               { return false, nil }
func (noGateway) Set(context.Context, []Copy, map[string][]string) (LeftOut, error) { return nil, nil }
func (noGateway) SetUnlisted(context.Context, []Copy, map[string][]string) (LeftOut, error) {
	return nil, nil
}
func (noGateway) Leave(context.Context, []string, map[string]time.Time) error { return nil }
func (noGateway) Pause(context.Context, map[string]time.Time) error           { return nil }
func (noGateway) Drop(context.Context, string, string) (bool, error)          { return false, nil }
func (noGateway) UnlistModelKeys(context.Context) error                       { return nil }
func (noGateway) HoldNoModelKeys(context.Context) error                       { return nil }

// gatewayFailed reads a gateway's failure as ErrGateway, with what the
// gateway said.
func gatewayFailed(err error) error {
	if err == nil {
		return nil
	}
	return errorx.Wrap(ErrGateway, err.Error())
}

// GatewayName is the gateway's name of the copy of the secret id it
// keeps for bot. Each bot given a secret has a copy of its own, so
// taking the secret back from one bot deletes that copy alone, which is
// the secret that bot's workspace binds (ADR-0296). It is a DNS label,
// as the gateway's name of a secret is.
func GatewayName(id, bot string) string {
	sum := sha256.Sum256([]byte("gateway\x00" + id + "\x00" + bot))
	return "g" + hex.EncodeToString(sum[:20])
}

// StandIn is the stand-in a bot whose secrets the gateway puts in
// sends in place of the secret id's value. It is of one length for
// every secret and bot, so none holds another.
func StandIn(id, bot string) string {
	sum := sha256.Sum256([]byte("stand-in\x00" + id + "\x00" + bot))
	return "garam-secret-" + hex.EncodeToString(sum[:20])
}

// Binding is one secret a bot's workspace binds where the gateway puts
// its secrets in: the stand-in the bot sends, the gateway's name of the
// copy kept for the bot, and the sites it is put in for. A model key's
// binding names its model API too, and its stand-in is what the bot's
// engine sends the gateway's LLM listener as its key (bot ADR 0096).
type Binding struct {
	// Secret is the hub's identifier of the secret.
	Secret      string
	Gateway     string
	Placeholder string
	Sites       []string
	// Model is a model key's model API, and empty for an HTTP secret.
	Model Provider
}

// WithCheck has a bot granted a secret use it in the gateway only where
// allowed says so now, as the permission check that also reads its
// organization's decision does. An allowance that rests on such a
// decision stands until the time answered with it, unless it is asked
// again; the zero time bounds none.
func WithCheck(allowed func(ctx context.Context, bot, id string) (bool, time.Time, error)) Option {
	return func(s *service) { s.allowed = allowed }
}

// WithOrganizations has the bots an organization decides for, whose
// check waits for garam, asked about after every other, which waits for
// none of theirs.
func WithOrganizations(decides func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.decides = decides }
}

// WithErrands has the bots that errands answers by the bot whose errands
// they do each reach its model with that bot's model keys, as that bot
// would: what they use is its use, held to its limits.
func WithErrands(errands func(ctx context.Context) (map[string][]string, error)) Option {
	return func(s *service) { s.errands = errands }
}

// WithChats gives the side Bots that chats answers, by the bot each holds
// a chat of, a copy of every HTTP secret that bot has the use of, each with
// a stand-in of its own, and has them reach its model as it does.
func WithChats(chats func(ctx context.Context) (map[string][]string, error)) Option {
	return func(s *service) { s.chats = chats }
}

// chatsByBot are the chats' side Bots, by the bot each holds a chat of.
func (s *service) chatsByBot(ctx context.Context) (map[string][]string, error) {
	if s.chats == nil {
		return nil, nil
	}
	chats, err := s.chats(ctx)
	if err != nil {
		return nil, fmt.Errorf("the chats: %w", err)
	}
	return chats, nil
}

// WithSides lends the workers that sides answers what each was picked of
// its bot's HTTP secrets, while a turn of it is in hand, and has each,
// as long as it is answered, reach its bot's model as an errand does. Without it no worker is lent
// any.
func WithSides(sides Sides) Option {
	return func(s *service) { s.sides = sides }
}

// WithClock sets what tells how long an allowance stands, in place of
// time.Now.
func WithClock(now func() time.Time) Option {
	return func(s *service) { s.now = now }
}

// gathered are the copies of the secrets given to the bots.
type gathered struct {
	copies []Copy
	// leads is the bot of each worker that has a copy among copies, and
	// odd why a worker is lent nothing for a fault of what Sides answers.
	leads map[string]string
	odd   error
	// left are the secrets some bot given them has no copy of for a
	// fault of the secret or its grant.
	left LeftOut
	// cloud are the settings a cloud's key was gathered by, nil where
	// none was or they name that cloud no longer.
	cloud *CloudSettings
	// denied says that a check did not allow a bot a secret given it, or
	// has not answered yet, so that a later one may.
	denied bool
}

// copies gathers the copy of every HTTP secret and model key the
// keyring holds a value of, for every bot granted it now and allowed it
// by the last check, in identifier and then bot order, with a Missing one for each
// bot granted a model key it has no use of. A model key that names no
// model, which the LLM gateway does not take, and a check that failed
// leave out that copy alone. A worker has a copy of an HTTP secret of
// its own beside its bot's, where lendable lends it one, and so has each
// side Bot of a chat of that bot. It asks no check itself. s.step is held.
func (s *service) copies(ctx context.Context) (gathered, error) {
	kept, err := s.kept(ctx)
	if err != nil {
		return gathered{}, err
	}
	lent, odd := s.lendable(ctx)
	chats, err := s.chatsByBot(ctx)
	if err != nil {
		return gathered{}, err
	}
	all := gathered{left: LeftOut{}, odd: odd, leads: map[string]string{}}
	// own are the bots given a key of their own of the API a cloud's
	// key speaks. They run on that or wait for it.
	own := map[string]bool{}
	for _, k := range kept {
		if k.Kind != KindHTTP && k.Kind != KindModel {
			continue
		}
		k, cloud := s.live(k)
		if cloud != nil {
			all.cloud = cloud
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return gathered{}, err
		}
		if k.Provider.cloud() {
			bots = slices.DeleteFunc(bots, func(bot string) bool { return own[bot] })
		} else if k.Provider == ProviderAnthropic {
			for _, bot := range bots {
				own[bot] = true
			}
		}
		if len(bots) == 0 {
			continue
		}
		if k.Kind == KindModel && len(k.AllowedModels) == 0 {
			all.left.Add(k.ID, errorx.Wrap(ErrNoModels, k.ID))
			all.copies = append(all.copies, missing(k, bots, MissingRefused)...)
			continue
		}
		value, err := s.valueOf(ctx, k, cloud)
		if errors.Is(err, ErrValueGone) {
			all.copies = append(all.copies, missing(k, bots, MissingValue)...)
			continue
		}
		if err != nil {
			return gathered{}, err
		}
		slices.Sort(bots)
		for _, bot := range bots {
			a := s.stands(use{bot: bot, secret: k.ID})
			if a.err != nil {
				all.left.Add(k.ID, fmt.Errorf("the secret %s: %w", k.ID, a.err))
			}
			if !a.ok {
				// A bot the hub no longer knows is allowed nothing later either.
				all.denied = all.denied || !errors.Is(a.err, participant.ErrUnknown)
				all.copies = append(all.copies, missing(k, []string{bot}, MissingRefused)...)
				continue
			}
			c := copyFor(k, bot, value)
			if cloud != nil {
				c.LLM.Runs, c.LLM.Direct = slices.Clone(k.AllowedModels), cloud.direct()
			}
			c.SpentUntil = s.spent[use{bot: bot, secret: k.ID}]
			all.copies = append(all.copies, c)
			if k.Kind != KindHTTP {
				continue
			}
			for _, side := range slices.Concat(chats[bot], lent[use{bot: bot, secret: k.ID}]) {
				all.copies = append(all.copies, copyFor(k, side, value))
				all.leads[side] = bot
			}
		}
	}
	return all, nil
}

// missing are the copies that say why none of bots, each granted k, has
// a use of it: none for an HTTP secret, in whose place nothing is used.
func missing(k Secret, bots []string, why Missing) []Copy {
	if k.Kind != KindModel {
		return nil
	}
	var all []Copy
	for _, bot := range slices.Sorted(slices.Values(bots)) {
		all = append(all, Copy{Bot: bot, Missing: why, Binding: Binding{Secret: k.ID, Model: k.Provider.API()}})
	}
	return all
}

// copyFor is the copy of the secret k with value that the gateway keeps
// for bot, with the stand-in the bot sends: a model key's with its LLM
// settings too.
func copyFor(k Secret, bot string, value Value) Copy {
	c := Copy{Bot: bot, Value: value, Binding: Binding{Secret: k.ID, Gateway: GatewayName(k.ID, bot),
		Placeholder: StandIn(k.ID, bot), Sites: slices.Clone(k.Sites)}}
	if k.Kind == KindModel {
		c.Binding.Model = k.Provider.API()
		c.LLM = &LLM{Provider: k.Provider.API(), AllowedModels: slices.Clone(k.AllowedModels), BasePath: k.Provider.basePath()}
	}
	return c
}

// askLimit bounds what one step asks the permission check in all. It is
// above what the check itself waits for garam (orgpolicy), so that its
// answer without garam is had.
const askLimit = 30 * time.Second

// askAtOnce is how many uses are asked about at a time, so that one
// organization that does not answer holds no other bot's turn back.
const askAtOnce = 16

// use is one bot's use of one secret.
type use struct{ bot, secret string }

// answer is what the permission check last said of a use. until is when
// an allowance of an organization stands no longer, zero for any other.
// turn is when it was asked, by service.turn.
type answer struct {
	ok    bool
	until time.Time
	err   error
	turn  int
}

// stands is what was last answered of u and holds now: nothing where it
// was an organization's allowance that is too old, or one of before an
// organization decided for the bot, which has no end. s.step is held.
func (s *service) stands(u use) answer {
	if s.allowed == nil {
		return answer{ok: true}
	}
	a := s.answers[u]
	if a.until.IsZero() && s.governed[u.bot] || !a.until.IsZero() && s.now().After(a.until) {
		return answer{}
	}
	return a
}

// questions are the uses to ask the permission check about: near are
// those it answers on this PC, and far those of the bots an
// organization decides for. turn is when they are asked, and whole says
// that they are all there are.
type questions struct {
	near, far []use
	turn      int
	whole     bool
}

// questionsOf are the questions about the uses of the secret id, of
// every secret where id is empty. s.step is held.
func (s *service) questionsOf(ctx context.Context, id string) (questions, error) {
	s.turn++
	q := questions{turn: s.turn}
	if s.allowed == nil {
		return q, nil
	}
	all, err := s.usesOf(ctx, id)
	if err != nil {
		return q, err
	}
	for _, u := range all {
		if s.decides != nil {
			far, err := s.decides(ctx, u.bot)
			if err == nil {
				s.governed[u.bot] = far
			}
			// One that cannot be told waits with those that may wait long.
			if far || err != nil {
				q.far = append(q.far, u)
				continue
			}
		}
		q.near = append(q.near, u)
	}
	return q, nil
}

// usesOf are the uses the bots were granted of the secret id, of every
// secret where id is empty, that the gateway puts in.
func (s *service) usesOf(ctx context.Context, id string) ([]use, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	var all []use
	for _, k := range kept {
		if k.Kind != KindHTTP && k.Kind != KindModel || id != "" && k.ID != id {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return nil, err
		}
		for _, bot := range slices.Sorted(slices.Values(bots)) {
			all = append(all, use{bot: bot, secret: k.ID})
		}
	}
	return all, nil
}

// ask asks the permission check about uses, askAtOnce at a time and
// askLimit in all. An answer counts though that time is over, as the
// check denies what it holds no current decision of. Where the time ends
// a check with an error, what was last answered stands as long as it
// may. No lock is held, so that a secret is taken back meanwhile.
func (s *service) ask(ctx context.Context, uses []use, turn int) map[use]answer {
	ctx, cancel := context.WithTimeout(ctx, s.askLimit)
	defer cancel()
	var (
		mu      sync.Mutex
		asking  sync.WaitGroup
		answers = map[use]answer{}
		slots   = make(chan struct{}, askAtOnce)
	)
	for _, u := range uses {
		slots <- struct{}{}
		asking.Go(func() {
			defer func() { <-slots }()
			ok, until, err := s.allowed(ctx, u.bot, u.secret)
			if err != nil && ctx.Err() != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			answers[u] = answer{ok: ok && err == nil, until: until, err: err, turn: turn}
		})
	}
	asking.Wait()
	return answers
}

// note keeps answers, but none of a use that was taken back or answered
// anew since it was asked, and no organization's allowance asked for
// before those were forgotten. s.step is held.
func (s *service) note(answers map[use]answer) {
	for u, a := range answers {
		if !a.until.IsZero() && a.turn <= s.forgotten {
			continue
		}
		if a.turn > s.ended[u] && a.turn > s.ended[use{secret: u.secret}] && a.turn >= s.answers[u].turn {
			s.answers[u] = a
		}
	}
}

// ForgetDecisions implements Service.
func (s *service) ForgetDecisions() {
	s.step.Lock()
	defer s.step.Unlock()
	s.turn++
	s.forgotten, s.asked = s.turn, false
	maps.DeleteFunc(s.answers, func(_ use, a answer) bool { return !a.until.IsZero() })
	s.behind.Store(true)
}

// end forgets what was answered of the uses of the secret id by bot, by
// every bot where bot is empty. s.step is held.
func (s *service) end(id, bot string) {
	s.turn++
	s.ended[use{bot: bot, secret: id}] = s.turn
	maps.DeleteFunc(s.answers, func(u use, _ answer) bool { return u.secret == id && (bot == "" || u.bot == bot) })
}

// SyncGateway implements Service. One step at a time changes the grants
// or brings the gateway in step with them, and no step waits for the
// permission check. The bots an organization decides for keep meanwhile
// what they were last allowed, as long as it stands. They are asked about
// whatever the first sync met, as a copy is taken out though the
// keyring does not answer.
func (s *service) SyncGateway(ctx context.Context) error {
	q := s.toAsk(ctx)
	left, err := s.askAndSync(ctx, q.near, q.turn, q.whole && len(q.far) == 0)
	if len(q.far) > 0 {
		left, err = s.askAndSync(ctx, q.far, q.turn, q.whole)
	}
	if err != nil {
		return err
	}
	return left.err()
}

// askAndSync asks about uses and brings the gateway in step with the
// answers. last says that every use was asked about then.
func (s *service) askAndSync(ctx context.Context, uses []use, turn int, last bool) (LeftOut, error) {
	answers := s.ask(ctx, uses, turn)
	s.step.Lock()
	defer s.step.Unlock()
	s.note(answers)
	s.asked = s.asked || last && turn > s.forgotten
	return s.sync(ctx)
}

// toAsk are the questions before a sync, none where the gateway does not
// run or they cannot be read, which the sync then answers.
func (s *service) toAsk(ctx context.Context) questions {
	s.step.Lock()
	defer s.step.Unlock()
	if !s.listed {
		// A mark of an earlier run says nothing of the grants now. One that
		// stays is taken back by the sync, or fails it.
		_ = s.gateway.UnlistModelKeys(ctx)
	}
	// Of a gateway that does not answer it is asked too, as what is denied
	// now may be there still.
	ready, unanswered := s.gateway.Ready(ctx)
	if !ready && unanswered == nil {
		return questions{turn: s.turn}
	}
	q, err := s.questionsOf(ctx, "")
	if err != nil {
		return questions{turn: q.turn}
	}
	// A sync that may reach no gateway counts for no later one.
	q.whole = unanswered == nil
	return q
}

// syncAfter is sync after a step of the secret id, and answers nothing
// of another secret that is left out. s.step is held.
func (s *service) syncAfter(ctx context.Context, id string) error {
	left, err := s.sync(ctx)
	if err != nil {
		return err
	}
	return left[id]
}

// sync sets the gateway's copies to those of every bot granted
// and allowed an HTTP secret or a model key, with the value the keyring
// holds now: a secret whose value the keyring no longer holds, and one
// taken back from a bot, is forgotten there. A copy that cannot be made
// or that the gateway does not take is left out and answered with why,
// and holds none of the others back. A table the gateway refuses is
// ErrGateway, and it keeps the copies it had. A gateway that is not
// ready is told only that no bot was given a model key, where none was:
// one given its key waits for the gateway to hold it. The model keys
// count as listed where the last sync did not fail, and Granting takes
// that back before a key is given. It asks no permission check, and has
// what the last one answered. s.step is held.
func (s *service) sync(ctx context.Context) (left LeftOut, err error) {
	// again is a sync that is due again whatever the keyring: the gateway
	// does not answer while a bot was given a key, a check denied a bot, or
	// a copy stayed that was to go.
	again, listed := false, false
	// unanswered is why a gateway did not say whether it is ready.
	var unanswered error
	// odd is why a worker is lent nothing, which holds no other back.
	var odd error
	defer func() {
		if unanswered != nil && err != nil {
			err = errors.Join(err, gatewayFailed(unanswered))
		}
		if !listed {
			if unlisted := s.gateway.UnlistModelKeys(ctx); unlisted != nil {
				err = errors.Join(err, gatewayFailed(unlisted))
			}
		}
		s.listed = listed && err == nil
		locked := errors.Is(err, ErrKeyringLocked)
		s.waits.Store(locked)
		// One that did not answer is tried again, whatever the keyring does.
		s.behind.Store(again || odd != nil || err != nil && (!locked || unanswered != nil))
		s.unfollowed = err
		// Joined only where there is one: a join of one hides its kind.
		if odd != nil {
			err = errors.Join(err, odd)
		}
	}()
	s.countSpent(ctx)
	if !s.listed {
		// A mark of an earlier run says nothing of the grants now. Where it
		// stays, the gateway is still told what is to go, and this is
		// answered at the end.
		_ = s.gateway.UnlistModelKeys(ctx)
	}
	// One that does not answer may hold what is to go all the same, so it
	// is given the table like one that does.
	ready, unanswered := s.gateway.Ready(ctx)
	if !ready && unanswered == nil {
		// The gateway of an app before may run still.
		if odd, err = s.dropDenied(ctx); err != nil {
			return nil, err
		}
		if again, err = s.modelKeyGiven(ctx); err != nil || again {
			return nil, err
		}
		err = gatewayFailed(s.gateway.HoldNoModelKeys(ctx))
		listed = err == nil
		return nil, err
	}
	all, err := s.copies(ctx)
	if err != nil {
		told, stayed := s.dropDenied(ctx)
		odd = told
		// What was not asked about yet may be denied.
		again = stayed != nil || !s.asked
		if stayed != nil {
			err = errors.Join(err, fmt.Errorf("%w: %w", errStayed, stayed))
		}
		return nil, err
	}
	// One that a table the gateway did not take leaves out may be there
	// still.
	for _, c := range all.copies {
		s.given[use{bot: c.Bot, secret: c.Binding.Secret}] = true
	}
	maps.Copy(s.leads, all.leads)
	odd = all.odd
	sides, err := s.sidesByBot(ctx)
	if err != nil {
		return nil, errors.Join(err, s.dropAllLent(ctx))
	}
	// Where no worker was told of yet, the lists of model keys stay
	// unmarked, so that none runs on the owner's login for want of its
	// bot's.
	set, untold := s.gateway.Set, s.sides != nil && s.known == nil
	if untold {
		set = s.gateway.SetUnlisted
	}
	unset, err := set(ctx, all.copies, sides)
	if err != nil {
		return nil, gatewayFailed(err)
	}
	s.cloudRead = all.cloud
	s.leads = all.leads
	clear(s.given)
	for _, c := range all.copies {
		s.given[use{bot: c.Bot, secret: c.Binding.Secret}] = true
	}
	s.unset.Store(&unset)
	for id, why := range unset {
		all.left.Add(id, gatewayFailed(why))
	}
	again, listed = all.denied, !untold
	return all.left, nil
}

// dropDenied takes the copies of the uses that are not granted or not
// allowed now out of the gateway, and pauses those that are spent for the
// day, which needs no value and so no keyring.
// The lists of model keys then name no such key, so they count as listed
// no more first. odd is why a worker is lent nothing. s.step is held.
func (s *service) dropDenied(ctx context.Context) (odd, err error) {
	// A list that stays keeps no copy in the gateway.
	unlisted := s.gateway.UnlistModelKeys(ctx)
	defer func() { err = errors.Join(gatewayFailed(unlisted), err) }()
	all, err := s.usesOf(ctx, "")
	if err != nil {
		if s.sides != nil {
			// No worker can be checked. Leave forgets the copies an app
			// before this one gave, which s.given does not have.
			err = errors.Join(err, s.dropAllLent(ctx),
				gatewayFailed(s.gateway.Leave(context.WithoutCancel(ctx), nil, nil)))
		}
		return nil, err
	}
	lent, odd := s.lendable(ctx)
	if lent == nil && odd != nil {
		if err := s.dropAllLent(ctx); err != nil {
			return odd, err
		}
	}
	// A chat whose bot cannot be told has no copy that stays.
	chats, unread := s.chatsByBot(ctx)
	odd = errors.Join(odd, unread)
	stays, names, spent := map[use]bool{}, []string{}, map[string]time.Time{}
	for _, u := range all {
		if stays[u] = s.stands(u).ok; !stays[u] {
			continue
		}
		name := GatewayName(u.secret, u.bot)
		if until, is := s.spent[u]; is {
			spent[name] = until
		} else {
			names = append(names, name)
		}
		for _, side := range slices.Concat(chats[u.bot], lent[u]) {
			stays[use{bot: side, secret: u.secret}] = true
			names = append(names, GatewayName(u.secret, side))
		}
	}
	// s.given knows nothing of what an app before this one gave. A use
	// that was not asked about yet is no denied one.
	if s.asked {
		if err := s.gateway.Leave(ctx, names, spent); err != nil {
			return odd, gatewayFailed(err)
		}
	}
	for u := range s.given {
		if stays[u] {
			continue
		}
		if _, err := s.gateway.Drop(ctx, u.secret, u.bot); err != nil {
			return odd, gatewayFailed(err)
		}
		delete(s.given, u)
	}
	return odd, gatewayFailed(s.gateway.Pause(ctx, spent))
}

// modelKeyGiven reports whether a bot was given a model key. It reads
// no value, so it asks nothing of the keyring.
func (s *service) modelKeyGiven(ctx context.Context) (bool, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return false, err
	}
	for _, k := range kept {
		if k.Kind != KindModel {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil || len(bots) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

// FollowSides implements Service.
//
// A caller holds to this:
//
//   - A turn starts: store it as in hand, call FollowSides, and hand it to
//     the side only where that answered nil.
//   - A turn ends: see that its sandbox stopped, store it as not in hand,
//     and call FollowSides, with context.WithoutCancel and a time limit of
//     its own rather than the turn's context.
//   - nil does not say that the side has a secret: the gateway may be
//     off, not checked yet, or have left one out. Bindings()[side] says
//     what it has.
func (s *service) FollowSides(ctx context.Context) error {
	s.step.Lock()
	defer s.step.Unlock()
	_, err := s.sync(ctx)
	return err
}

// FollowChats implements Service.
func (s *service) FollowChats(ctx context.Context) error {
	s.step.Lock()
	defer s.step.Unlock()
	_, _ = s.sync(ctx)
	return s.unfollowed
}

// GatewayWaits reports whether a locked keyring held the last
// SyncGateway back, leaving the gateway with the copies it had.
func (s *service) GatewayWaits() bool { return s.waits.Load() }

// GatewayBehind implements Service.
func (s *service) GatewayBehind() bool { return s.behind.Load() }

// Bindings answers, by bot, the bindings of every copy the gateway
// keeps, none where the gateway is not ready (bot ADR 0086).
func (s *service) Bindings(ctx context.Context) (map[string][]Binding, error) {
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return map[string][]Binding{}, gatewayFailed(err)
	}
	s.step.Lock()
	all, err := s.copies(ctx)
	s.step.Unlock()
	if err != nil {
		return nil, err
	}
	var unset LeftOut
	if u := s.unset.Load(); u != nil {
		unset = *u
	}
	bound := map[string][]Binding{}
	for _, c := range all.copies {
		if c.Missing == "" && unset[c.Binding.Secret] == nil {
			bound[c.Bot] = append(bound[c.Bot], c.Binding)
		}
	}
	return bound, nil
}
