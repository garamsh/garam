package secret

import (
	"context"
	"errors"
	"slices"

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
	// Put keeps value as the secret id's, sent only to sites, in place
	// of what the gateway held under id. A PC with no gateway answers
	// nil and keeps nothing.
	Put(ctx context.Context, id string, value Value, sites []string) error
	// Delete forgets the secret id. One the gateway does not hold is no
	// error.
	Delete(ctx context.Context, id string) error
	// Held answers the identifiers of the secrets the gateway holds,
	// none on a PC with no gateway.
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

// inGateway reports whether kept is a secret the gateway keeps now: an
// HTTP secret, on a PC whose gateway is ready.
func (s *service) inGateway(ctx context.Context, kept Secret) (bool, error) {
	if kept.Kind != KindHTTP {
		return false, nil
	}
	ready, err := s.gateway.Ready(ctx)
	return ready, gatewayFailed(err)
}

// putInGateway keeps an HTTP secret's value in a gateway that is ready;
// any other kind, and any secret on a PC with no gateway ready, is not
// kept there.
func (s *service) putInGateway(ctx context.Context, kept Secret, value Value) error {
	if in, err := s.inGateway(ctx, kept); err != nil || !in {
		return err
	}
	return gatewayFailed(s.gateway.Put(ctx, kept.ID, value, kept.Sites))
}

// SyncGateway puts every HTTP secret the hub holds, with the value the
// keyring holds now, in the gateway, and has it forget every other. A
// secret whose value the keyring no longer holds is forgotten there.
// It goes on past a secret the gateway refuses, and answers ErrGateway
// naming each.
func (s *service) SyncGateway(ctx context.Context) error {
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return gatewayFailed(err)
	}
	kept, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	held := map[string]bool{}
	for _, k := range kept {
		if k.Kind != KindHTTP {
			continue
		}
		value, err := s.keyring.Get(ctx, ref(k.ID))
		if errors.Is(err, ErrValueGone) {
			continue
		}
		if err != nil {
			return err
		}
		held[k.ID] = true
		if err := s.gateway.Put(ctx, k.ID, value, k.Sites); err != nil {
			failed = append(failed, errorx.Wrap(err, k.ID))
		}
	}
	there, err := s.gateway.Held(ctx)
	if err != nil {
		return gatewayFailed(err)
	}
	slices.Sort(there)
	for _, id := range there {
		if held[id] {
			continue
		}
		if err := s.gateway.Delete(ctx, id); err != nil {
			failed = append(failed, errorx.Wrap(err, id))
		}
	}
	return gatewayFailed(errors.Join(failed...))
}
