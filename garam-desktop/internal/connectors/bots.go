package connectors

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func (s *service) Give(ctx context.Context, id, bot string) error {
	c, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionToolCall, Resource: c.ID})
}

// TakeBack does not ask for the connector, so a grant left on one that
// is gone can still be taken back.
func (s *service) TakeBack(ctx context.Context, id, bot string) error {
	return s.grants.Revoke(ctx, permission.Grant{Principal: bot, Action: permission.ActionToolCall, Resource: id})
}
