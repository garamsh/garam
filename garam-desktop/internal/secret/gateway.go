package secret

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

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
	// same steps as before it was added.
	Ready(ctx context.Context) (bool, error)
	// Set gives the gateway every copy it keeps, in place of all it kept
	// before: the gateway's table is set whole, so a copy left out is
	// forgotten.
	Set(ctx context.Context, copies []Copy) error
	// HoldNoModelKeys records, for a gateway that is not ready, that no
	// bot was given a model key, so the PC's daemon, which waits to be
	// told of every bot's, runs them on the owner's login.
	HoldNoModelKeys(ctx context.Context) error
}

// Copy is one secret's value as the gateway keeps it for one bot.
type Copy struct {
	Bot     string
	Binding Binding
	Value   Value
	// LLM is a model key's LLM settings, nil for an HTTP secret.
	LLM *LLM
}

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

func (noGateway) Ready(context.Context) (bool, error)   { return false, nil }
func (noGateway) Set(context.Context, []Copy) error     { return nil }
func (noGateway) HoldNoModelKeys(context.Context) error { return nil }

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

// copies answers the copy of every HTTP secret and model key the
// keyring holds a value of, for every bot granted it and allowed it
// now, in identifier and then bot order, and the identifiers of the
// model keys given to a bot that the LLM gateway does not take, as they
// name no model.
func (s *service) copies(ctx context.Context) ([]Copy, []string, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	var all []Copy
	var unfit []string
	for _, k := range kept {
		if k.Kind != KindHTTP && k.Kind != KindModel {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil || len(bots) == 0 {
			if err != nil {
				return nil, nil, err
			}
			continue
		}
		if k.Kind == KindModel && len(k.AllowedModels) == 0 {
			unfit = append(unfit, k.ID)
			continue
		}
		value, err := s.keyring.Get(ctx, ref(k.ID))
		if errors.Is(err, ErrValueGone) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		slices.Sort(bots)
		for _, bot := range bots {
			if s.allowed != nil {
				ok, err := s.allowed(ctx, bot, k.ID)
				if err != nil {
					return nil, nil, err
				}
				if !ok {
					continue
				}
			}
			all = append(all, copyFor(k, bot, value))
		}
	}
	return all, unfit, nil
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

// SyncGateway sets the gateway's copies to those of every bot granted
// and allowed an HTTP secret or a model key, with the value the keyring
// holds now: a secret whose value the keyring no longer holds, and one
// taken back from a bot, is forgotten there. A table the gateway
// refuses is ErrGateway, and it keeps the copies it had; each model key
// given to a bot that names no model is ErrNoModels. A gateway that is
// not ready is told only that no bot was given a model key, where none
// was: one given its key waits for the gateway to hold it.
func (s *service) SyncGateway(ctx context.Context) (err error) {
	defer func() { s.waits.Store(errors.Is(err, ErrKeyringLocked)) }()
	ready, err := s.gateway.Ready(ctx)
	if err != nil {
		return gatewayFailed(err)
	}
	if !ready {
		given, err := s.modelKeyGiven(ctx)
		if err != nil || given {
			return err
		}
		return gatewayFailed(s.gateway.HoldNoModelKeys(ctx))
	}
	copies, unfit, err := s.copies(ctx)
	if err != nil {
		return err
	}
	failed := gatewayFailed(s.gateway.Set(ctx, copies))
	if len(unfit) > 0 {
		return errors.Join(failed, errorx.Wrap(ErrNoModels, strings.Join(unfit, ", ")))
	}
	return failed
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

// Bindings answers, by bot, the bindings of every copy the gateway
// keeps, none where the gateway is not ready (bot ADR 0086).
func (s *service) Bindings(ctx context.Context) (map[string][]Binding, error) {
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return map[string][]Binding{}, gatewayFailed(err)
	}
	copies, _, err := s.copies(ctx)
	if err != nil {
		return nil, err
	}
	bound := map[string][]Binding{}
	for _, c := range copies {
		bound[c.Bot] = append(bound[c.Bot], c.Binding)
	}
	return bound, nil
}
