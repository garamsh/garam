package secret

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Give keeps the bot's variable before its grant, so a variable the
// hub cannot keep gives the bot nothing.
func (s *service) Give(ctx context.Context, id, bot, env string) error {
	if env != "" && (!envName.MatchString(env) || s.reserved(env)) {
		return ErrEnv
	}
	if _, err := s.repository.Get(ctx, id); err != nil {
		return err
	}
	if err := s.repository.SetVariable(ctx, id, bot, env); err != nil {
		return err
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
	if err := s.repository.SetVariable(ctx, id, bot, ""); err != nil {
		return err
	}
	// The bot's copy goes from the gateway at once: a Machine made with
	// its binding cannot be changed, and the gateway then refuses a
	// request that needs it (mvmd MA-53).
	return s.SyncGateway(ctx)
}

// Environment reads each secret given to the bot with a variable from
// the keyring now, so a secret taken back, or removed, is in no answer
// after. A secret whose value the keyring no longer holds is left out,
// and where two secrets name one variable the first in identifier
// order is given it. A variable the harness reserves, kept from before
// it was reserved, refuses the whole answer with ErrEnvRefused naming
// each such variable: the bot's code counts on the variable, so the
// message is not given without it, and the adapter would refuse it
// with it. A bot whose requests go through the gateway is
// given an HTTP secret's stand-in in place of its value, which the
// gateway puts in (ADR-0296), and no model key, which reaches its
// engine through the LLM gateway alone (ADR-0314).
func (s *service) Environment(ctx context.Context, bot string) (map[string]Value, error) {
	standIns := false
	if s.standIns != nil {
		ready, err := s.gateway.Ready(ctx)
		if err != nil {
			return nil, gatewayFailed(err)
		}
		if ready {
			if standIns, err = s.standIns(ctx, bot); err != nil {
				return nil, err
			}
		}
	}
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	env := map[string]Value{}
	var refused []string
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
		if standIns && k.Kind == KindModel {
			// Its engine reaches its model through the LLM gateway, with
			// the stand-in its workspace binds (ADR-0314).
			continue
		}
		if s.reserved(name) {
			refused = append(refused, name)
			continue
		}
		value, err := s.keyring.Get(ctx, ref(k.ID))
		if errors.Is(err, ErrValueGone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if standIns && k.Kind == KindHTTP {
			value = Value(StandIn(k.ID, bot))
		}
		env[name] = value
	}
	if len(refused) > 0 {
		slices.Sort(refused)
		return nil, fmt.Errorf("%w: %s", ErrEnvRefused, strings.Join(slices.Compact(refused), ", "))
	}
	return env, nil
}
