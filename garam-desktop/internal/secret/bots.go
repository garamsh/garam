package secret

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Give refuses a secret of KindOther before it grants anything, so no
// bot is given a secret that no route reaches it with.
func (s *service) Give(ctx context.Context, id, bot string) error {
	kept, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if kept.Kind == KindOther {
		return ErrNoRoute
	}
	if err := s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id}); err != nil {
		return err
	}
	return s.SyncGateway(ctx)
}

func (s *service) TakeBack(ctx context.Context, id, bot string) error {
	if err := s.grants.Revoke(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id}); err != nil {
		return err
	}
	// The bot's copy goes from the gateway at once, and the gateway then
	// refuses a request that needs it.
	return s.SyncGateway(ctx)
}
