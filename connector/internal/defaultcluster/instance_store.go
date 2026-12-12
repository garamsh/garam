package defaultcluster

import (
	"context"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

// instanceStore is one instance's identity.Store over the one state the
// service keeps.
type instanceStore struct {
	s   *service
	grn string
}

var _ identity.Store = instanceStore{}

// Load implements identity.Store.
func (i instanceStore) Load(context.Context) (identity.State, error) {
	i.s.mu.Lock()
	defer i.s.mu.Unlock()
	held := i.s.state.Held[i.grn]
	if held == nil {
		return identity.State{}, nil
	}
	return held.Identity, nil
}

// Save implements identity.Store. An instance the service forgot is not
// written back.
func (i instanceStore) Save(ctx context.Context, state identity.State) error {
	i.s.mu.Lock()
	defer i.s.mu.Unlock()
	held := i.s.state.Held[i.grn]
	if held == nil {
		return errorx.New(errorx.KindFailedPrecondition,
			"the default instance is not held")
	}
	held.Identity = state
	return i.s.saveLocked(ctx)
}

// newIdentity returns the identity of an instance the state holds.
func (s *service) newIdentity(ctx context.Context,
	grn string) (identity.Service, error) {
	return identity.NewService(ctx, identity.Config{
		Store: instanceStore{s: s, grn: grn}, Garam: s.cfg.Garam,
		Log: s.cfg.Log.With("instance", grn), Now: s.cfg.Now,
		Sleep: s.cfg.Sleep, GenerateKey: s.cfg.GenerateKey})
}
