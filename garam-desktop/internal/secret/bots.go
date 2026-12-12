package secret

import (
	"context"
	"errors"
	"slices"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Give keeps the bot's variable before its grant, so a variable the
// hub cannot keep gives the bot nothing.
func (s *service) Give(ctx context.Context, id, bot, env string) error {
	if env != "" && (!envName.MatchString(env) || agent.ReservedEnvironmentName(env)) {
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

// Environment reads each secret given to the bot with a variable from
// the keyring now, so a secret taken back, or removed, is in no answer
// after. A secret whose value the keyring no longer holds is left out,
// and where two secrets name one variable the first in identifier
// order is given it.
func (s *service) Environment(ctx context.Context, bot string) (map[string]Value, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	env := map[string]Value{}
	for _, k := range kept {
		variables, err := s.repository.Variables(ctx, k.ID)
		if err != nil {
			return nil, err
		}
		name := variables[bot]
		if _, taken := env[name]; name == "" || taken {
			continue
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(bots, bot) {
			continue
		}
		value, err := s.keyring.Get(ctx, ref(k.ID))
		if errors.Is(err, ErrValueGone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		env[name] = value
	}
	return env, nil
}
