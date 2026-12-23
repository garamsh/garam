package secret

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Give refuses a secret of KindOther before it grants anything, so no
// bot is given a secret that no route reaches it with.
func (s *service) Give(ctx context.Context, id, bot string) error {
	return s.Granting(ctx, id, func(ctx context.Context) error {
		return s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id})
	})
}

// Granting has the model keys count as listed no more before one is
// granted, so that no bot is run on the owner's login in place of it.
func (s *service) Granting(ctx context.Context, id string, grant func(context.Context) error) error {
	s.step.Lock()
	defer s.step.Unlock()
	kept, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if kept.Kind == KindOther {
		return ErrNoRoute
	}
	if kept.Kind == KindModel {
		s.listed = false
		if err := s.gateway.UnlistModelKeys(ctx); err != nil {
			return gatewayFailed(err)
		}
	}
	granted := grant(ctx)
	// A grant that failed may have been stored all the same.
	synced := s.syncAfter(ctx, id)
	if granted == nil {
		return synced
	}
	return errors.Join(granted, synced)
}

func (s *service) TakeBack(ctx context.Context, id, bot string) error {
	s.step.Lock()
	defer s.step.Unlock()
	if err := s.grants.Revoke(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id}); err != nil {
		return err
	}
	// The bot's copy goes from the gateway at once, and the gateway then
	// refuses a request that needs it.
	// Another bot's copy left out is no failure of taking this one's back.
	_, err := s.sync(ctx)
	return err
}
