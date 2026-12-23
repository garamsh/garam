package secret

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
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
	Set(ctx context.Context, copies []Copy) (LeftOut, error)
	// Drop takes the copy of the secret id for bot out of those Set was
	// last given, and leaves the others as they are. It is false where
	// Set was given none yet.
	Drop(ctx context.Context, id, bot string) (bool, error)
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
// goes in, the models a request may name, and the owner's limits on
// one Machine's use of it.
type LLM struct {
	Provider      Provider
	AllowedModels []string
	Limits        Limits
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

func (noGateway) Ready(context.Context) (bool, error)                { return false, nil }
func (noGateway) Set(context.Context, []Copy) (LeftOut, error)       { return nil, nil }
func (noGateway) Drop(context.Context, string, string) (bool, error) { return false, nil }
func (noGateway) UnlistModelKeys(context.Context) error              { return nil }
func (noGateway) HoldNoModelKeys(context.Context) error              { return nil }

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
// organization's decision does.
func WithCheck(allowed func(ctx context.Context, bot, id string) (bool, error)) Option {
	return func(s *service) { s.allowed = allowed }
}

// gathered are the copies of the secrets given to the bots.
type gathered struct {
	copies []Copy
	// left are the secrets some bot given them has no copy of for a
	// fault of the secret or its grant.
	left LeftOut
	// denied says that a check did not allow a bot a secret given it, or
	// has not answered yet, so that a later one may.
	denied bool
}

// copies gathers the copy of every HTTP secret and model key the
// keyring holds a value of, for every bot granted it now and allowed it
// by the last check, in identifier and then bot order, with a Missing one for each
// bot granted a model key it has no use of. A model key that names no
// model, which the LLM gateway does not take, and a check that failed
// leave out that copy alone. It asks no check itself. s.step is held.
func (s *service) copies(ctx context.Context) (gathered, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return gathered{}, err
	}
	all := gathered{left: LeftOut{}}
	for _, k := range kept {
		if k.Kind != KindHTTP && k.Kind != KindModel {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return gathered{}, err
		}
		if len(bots) == 0 {
			continue
		}
		if k.Kind == KindModel && len(k.AllowedModels) == 0 {
			all.left.Add(k.ID, errorx.Wrap(ErrNoModels, k.ID))
			all.copies = append(all.copies, missing(k, bots, MissingRefused)...)
			continue
		}
		value, err := s.keyring.Get(ctx, ref(k.ID))
		if errors.Is(err, ErrValueGone) {
			all.copies = append(all.copies, missing(k, bots, MissingValue)...)
			continue
		}
		if err != nil {
			return gathered{}, err
		}
		slices.Sort(bots)
		for _, bot := range bots {
			a := s.answers[use{bot: bot, secret: k.ID}]
			if s.allowed == nil {
				a.ok = true
			}
			if a.err != nil {
				all.left.Add(k.ID, fmt.Errorf("the secret %s: %w", k.ID, a.err))
			}
			if !a.ok {
				// A bot the hub no longer knows is allowed nothing later either.
				all.denied = all.denied || !errors.Is(a.err, participant.ErrUnknown)
				all.copies = append(all.copies, missing(k, []string{bot}, MissingRefused)...)
				continue
			}
			all.copies = append(all.copies, copyFor(k, bot, value))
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
		all = append(all, Copy{Bot: bot, Missing: why, Binding: Binding{Secret: k.ID, Model: k.Provider}})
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
		c.Binding.Model = k.Provider
		c.LLM = &LLM{Provider: k.Provider, AllowedModels: slices.Clone(k.AllowedModels), Limits: k.Limits}
	}
	return c
}

// askLimit bounds what one step asks the permission check in all, which
// asks a registered bot's organization at garam.
const askLimit = 30 * time.Second

// use is one bot's use of one secret.
type use struct{ bot, secret string }

// answer is what the permission check last said of a use. turn is when
// it was asked, by service.turn.
type answer struct {
	ok   bool
	err  error
	turn int
}

// usesOf are the uses of the secret id that a check answers, of every
// secret where id is empty, with the turn they are asked at. s.step is
// held.
func (s *service) usesOf(ctx context.Context, id string) ([]use, int, error) {
	s.turn++
	if s.allowed == nil {
		return nil, s.turn, nil
	}
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, s.turn, err
	}
	var all []use
	for _, k := range kept {
		if k.Kind != KindHTTP && k.Kind != KindModel || id != "" && k.ID != id {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return nil, s.turn, err
		}
		for _, bot := range slices.Sorted(slices.Values(bots)) {
			all = append(all, use{bot: bot, secret: k.ID})
		}
	}
	return all, s.turn, nil
}

// ask asks the permission check about each of uses, askLimit in all. One
// it had no answer to in that time has none, and what was last answered
// stands: a garam that does not answer takes no secret from a bot. No
// lock is held, so that a secret is taken back meanwhile.
func (s *service) ask(ctx context.Context, uses []use, turn int) map[use]answer {
	ctx, cancel := context.WithTimeout(ctx, s.askLimit)
	defer cancel()
	answers := map[use]answer{}
	for _, u := range uses {
		ok, err := s.allowed(ctx, u.bot, u.secret)
		if ctx.Err() != nil {
			break
		}
		answers[u] = answer{ok: ok && err == nil, err: err, turn: turn}
	}
	return answers
}

// note keeps answers, but none of a use that was taken back or answered
// anew since it was asked. s.step is held.
func (s *service) note(answers map[use]answer) {
	for u, a := range answers {
		if a.turn > s.ended[u] && a.turn > s.ended[use{secret: u.secret}] && a.turn >= s.answers[u].turn {
			s.answers[u] = a
		}
	}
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
// permission check.
func (s *service) SyncGateway(ctx context.Context) error {
	uses, turn := s.toAsk(ctx)
	answers := s.ask(ctx, uses, turn)
	s.step.Lock()
	defer s.step.Unlock()
	s.note(answers)
	left, err := s.sync(ctx)
	if err != nil {
		return err
	}
	return left.err()
}

// toAsk are the uses to ask about before a sync, none where the gateway
// does not run or they cannot be read, which the sync then answers.
func (s *service) toAsk(ctx context.Context) ([]use, int) {
	s.step.Lock()
	defer s.step.Unlock()
	if !s.listed {
		// A mark of an earlier run says nothing of the grants now. One that
		// stays is taken back by the sync, or fails it.
		_ = s.gateway.UnlistModelKeys(ctx)
	}
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return nil, s.turn
	}
	uses, turn, err := s.usesOf(ctx, "")
	if err != nil {
		return nil, turn
	}
	return uses, turn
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
	// again is a sync that took place and is due again: the gateway does
	// not answer while a bot was given a key, or a check denied a bot.
	again, listed := false, false
	defer func() {
		if !listed {
			if unlisted := s.gateway.UnlistModelKeys(ctx); unlisted != nil {
				err = errors.Join(err, gatewayFailed(unlisted))
			}
		}
		s.listed = listed && err == nil
		locked := errors.Is(err, ErrKeyringLocked)
		s.waits.Store(locked)
		s.behind.Store(again || err != nil && !locked)
	}()
	if !s.listed {
		// A mark of an earlier run says nothing of the grants now.
		if err := s.gateway.UnlistModelKeys(ctx); err != nil {
			return nil, gatewayFailed(err)
		}
	}
	ready, err := s.gateway.Ready(ctx)
	if err != nil {
		return nil, gatewayFailed(err)
	}
	if !ready {
		if again, err = s.modelKeyGiven(ctx); err != nil || again {
			return nil, err
		}
		err = gatewayFailed(s.gateway.HoldNoModelKeys(ctx))
		listed = err == nil
		return nil, err
	}
	all, err := s.copies(ctx)
	if err != nil {
		return nil, err
	}
	unset, err := s.gateway.Set(ctx, all.copies)
	if err != nil {
		return nil, gatewayFailed(err)
	}
	s.unset.Store(&unset)
	for id, why := range unset {
		all.left.Add(id, gatewayFailed(why))
	}
	again, listed = all.denied, true
	return all.left, nil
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
