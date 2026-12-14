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

// Gateway is where the hub keeps, beside the keyring, a copy of the
// value of each HTTP secret and model key given to a bot on a PC that
// runs mvmd for garam (#2467, ADR-0263, ADR-0312): an HTTP secret with
// its sites, which mvmd's egress gateway puts in a bot's requests, and
// a model key with its LLM settings, which mvmd's LLM gateway puts in a
// bot's model requests. A secret of another kind never reaches it, as
// it is no HTTP value.
type Gateway interface {
	// Ready reports whether the gateway keeps secrets now. The hub asks
	// nothing more of one that does not, so a PC without mvmd takes the
	// same steps as before the gateway was added.
	Ready(ctx context.Context) (bool, error)
	// Put keeps value under name, a copy's GatewayName, sent only to
	// sites, in place of what the gateway held under name. llm is nil
	// for an HTTP secret, and for a model key the LLM settings the LLM
	// gateway holds it to. A PC with no gateway answers nil and keeps
	// nothing.
	Put(ctx context.Context, name string, value Value, sites []string, llm *LLM) error
	// Delete forgets the copy name. One the gateway does not hold is no
	// error.
	Delete(ctx context.Context, name string) error
	// Held answers the names of the copies the gateway holds, none on a
	// PC with no gateway.
	Held(ctx context.Context) ([]string, error)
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
// models, which the LLM gateway does not take: the hub keeps no copy of
// it, and no bot on mvmd reaches its model with it until the owner
// names the models it allows.
var ErrNoModels = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.no_models",
	"the model key allows no named model, and mvmd's LLM gateway takes a key only for the models it names; name them", nil)

// ErrGateway is a secret the hub keeps in the keyring and the gateway
// did not take, or did not forget. The hub tries again when it next
// brings the gateway in step (Service.SyncGateway). No message it
// carries holds the value.
var ErrGateway = errorx.NewWithCode(errorx.KindUnavailable, "secret.gateway_refused",
	"the secret is kept in the keyring, and mvmd's egress gateway did not take the change", nil)

// Option sets what NewService is not given positionally.
type Option func(*service)

// WithGateway keeps each HTTP secret in gateway too. Without it the hub
// has no gateway, as on a PC without mvmd.
func WithGateway(gateway Gateway) Option {
	return func(s *service) { s.gateway = gateway }
}

// noGateway is the Gateway of a PC without one.
type noGateway struct{}

func (noGateway) Ready(context.Context) (bool, error)                      { return false, nil }
func (noGateway) Put(context.Context, string, Value, []string, *LLM) error { return nil }
func (noGateway) Delete(context.Context, string) error                     { return nil }
func (noGateway) Held(context.Context) ([]string, error)                   { return nil, nil }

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
// the secret that bot's Machine binds (ADR-0296, bot ADR 0086). It is a
// DNS label, as a Machine API name is.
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
// binding names its model API and has no stand-in: the daemon draws one
// at random for each Machine, which the bot's engine sends to the LLM
// gateway as its key (mvmd ADR 0111 item 4, bot ADR 0092).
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

// WithStandIns gives a bot for which works says so, a bot whose
// workspace's requests go through the gateway, each variable's stand-in
// in place of its value.
func WithStandIns(works func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.standIns = works }
}

// copyOf is one secret's value as the gateway keeps it for one bot.
type copyOf struct {
	bot     string
	binding Binding
	value   Value
	// llm is a model key's LLM settings, nil for an HTTP secret.
	llm *LLM
}

// copies answers the copy of every HTTP secret and model key the
// keyring holds a value of, for every bot granted it and allowed it
// now, in identifier and then bot order, and the identifiers of the
// model keys given to a bot that the LLM gateway does not take, as they
// name no model.
func (s *service) copies(ctx context.Context) ([]copyOf, []string, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	var all []copyOf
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
// for bot: an HTTP secret's with the stand-in the bot sends, and a model
// key's with its LLM settings and no stand-in.
func copyFor(k Secret, bot string, value Value) copyOf {
	c := copyOf{bot: bot, value: value, binding: Binding{Secret: k.ID, Gateway: GatewayName(k.ID, bot), Sites: slices.Clone(k.Sites)}}
	if k.Kind == KindModel {
		c.binding.Model = k.Provider
		c.llm = &LLM{Provider: k.Provider, AllowedModels: slices.Clone(k.AllowedModels), Limits: k.Limits}
		return c
	}
	c.binding.Placeholder = StandIn(k.ID, bot)
	return c
}

// SyncGateway puts, for every bot granted and allowed an HTTP secret or
// a model key, its copy with the value the keyring holds now in the
// gateway, and has it forget every other. A secret whose value the
// keyring no longer holds, and one taken back from a bot, is forgotten
// there. It goes on past a copy the gateway refuses, and answers
// ErrGateway naming each, and ErrNoModels naming each model key given
// to a bot that names no model.
func (s *service) SyncGateway(ctx context.Context) error {
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return gatewayFailed(err)
	}
	copies, unfit, err := s.copies(ctx)
	if err != nil {
		return err
	}
	var failed []error
	held := map[string]bool{}
	for _, c := range copies {
		held[c.binding.Gateway] = true
		if err := s.gateway.Put(ctx, c.binding.Gateway, c.value, c.binding.Sites, c.llm); err != nil {
			failed = append(failed, errorx.Wrap(err, c.binding.Secret+" for "+c.bot))
		}
	}
	there, err := s.gateway.Held(ctx)
	if err != nil {
		return gatewayFailed(err)
	}
	slices.Sort(there)
	for _, name := range there {
		if held[name] {
			continue
		}
		if err := s.gateway.Delete(ctx, name); err != nil {
			failed = append(failed, errorx.Wrap(err, name))
		}
	}
	if len(unfit) > 0 {
		return errors.Join(gatewayFailed(errors.Join(failed...)), errorx.Wrap(ErrNoModels, strings.Join(unfit, ", ")))
	}
	return gatewayFailed(errors.Join(failed...))
}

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
		bound[c.bot] = append(bound[c.bot], c.binding)
	}
	return bound, nil
}
