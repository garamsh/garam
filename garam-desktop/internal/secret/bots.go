package secret

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Give keeps the bot's variable before its grant, so a variable the
// hub cannot keep gives the bot nothing.
func (s *service) Give(ctx context.Context, id, bot, env string) error {
	if env != "" && !envName.MatchString(env) {
		return ErrEnv
	}
	if _, err := s.repository.Get(ctx, id); err != nil {
		return err
	}
	if err := s.repository.SetVariable(ctx, id, bot, env); err != nil {
		return err
	}
	return s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id})
}

func (s *service) TakeBack(ctx context.Context, id, bot string) error {
	if err := s.grants.Revoke(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id}); err != nil {
		return err
	}
	return s.repository.SetVariable(ctx, id, bot, "")
}
