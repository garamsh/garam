package secret

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Gateway is where the hub keeps, beside the keyring, the value of each
// HTTP secret with its sites for a gateway that puts it in a bot's
// requests: mvmd's egress gateway on a PC that runs mvmd for garam
// (#2467, ADR-0263). A model key and a secret of another kind never
// reach it: a model key's route is the LLM gateway, and a secret of
// another kind is no HTTP value.
type Gateway interface {
	// Ready reports whether the gateway keeps secrets now. The hub asks
	// nothing more of one that does not, so a PC without mvmd takes the
	// same steps as before the gateway was added.
	Ready(ctx context.Context) (bool, error)
	// Put keeps value under name, a copy's GatewayName, sent only to
	// sites, in place of what the gateway held under name. A PC with no
	// gateway answers nil and keeps nothing.
	Put(ctx context.Context, name string, value Value, sites []string) error
	// Delete forgets the copy name. One the gateway does not hold is no
	// error.
	Delete(ctx context.Context, name string) error
	// Held answers the names of the copies the gateway holds, none on a
	// PC with no gateway.
	Held(ctx context.Context) ([]string, error)
}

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

func (noGateway) Ready(context.Context) (bool, error)                { return false, nil }
func (noGateway) Put(context.Context, string, Value, []string) error { return nil }
func (noGateway) Delete(context.Context, string) error               { return nil }
func (noGateway) Held(context.Context) ([]string, error)             { return nil, nil }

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
// copy kept for the bot, and the sites it is put in for.
type Binding struct {
	// Secret is the hub's identifier of the secret.
	Secret      string
	Gateway     string
	Placeholder string
	Sites       []string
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
}

// copies answers the copy of every HTTP secret the keyring holds a
// value of, for every bot granted it and allowed it now, in identifier
// and then bot order.
func (s *service) copies(ctx context.Context) ([]copyOf, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	var all []copyOf
	for _, k := range kept {
		if k.Kind != KindHTTP {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil || len(bots) == 0 {
			if err != nil {
				return nil, err
			}
			continue
		}
		value, err := s.keyring.Get(ctx, ref(k.ID))
		if errors.Is(err, ErrValueGone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		slices.Sort(bots)
		for _, bot := range bots {
			if s.allowed != nil {
				ok, err := s.allowed(ctx, bot, k.ID)
				if err != nil {
					return nil, err
				}
				if !ok {
					continue
				}
			}
			all = append(all, copyOf{bot: bot, value: value, binding: Binding{
				Secret: k.ID, Gateway: GatewayName(k.ID, bot), Placeholder: StandIn(k.ID, bot), Sites: slices.Clone(k.Sites),
			}})
		}
	}
	return all, nil
}

// SyncGateway puts, for every bot granted and allowed an HTTP secret,
// its copy with the value the keyring holds now in the gateway, and has
// it forget every other. A secret whose value the keyring no longer
// holds, and one taken back from a bot, is forgotten there. It goes on
// past a copy the gateway refuses, and answers ErrGateway naming each.
func (s *service) SyncGateway(ctx context.Context) error {
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return gatewayFailed(err)
	}
	copies, err := s.copies(ctx)
	if err != nil {
		return err
	}
	var failed []error
	held := map[string]bool{}
	for _, c := range copies {
		held[c.binding.Gateway] = true
		if err := s.gateway.Put(ctx, c.binding.Gateway, c.value, c.binding.Sites); err != nil {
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
	return gatewayFailed(errors.Join(failed...))
}

// Bindings answers, by bot, the bindings of every copy the gateway
// keeps, none where the gateway is not ready (bot ADR 0086).
func (s *service) Bindings(ctx context.Context) (map[string][]Binding, error) {
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return map[string][]Binding{}, gatewayFailed(err)
	}
	copies, err := s.copies(ctx)
	if err != nil {
		return nil, err
	}
	bound := map[string][]Binding{}
	for _, c := range copies {
		bound[c.bot] = append(bound[c.bot], c.binding)
	}
	return bound, nil
}
