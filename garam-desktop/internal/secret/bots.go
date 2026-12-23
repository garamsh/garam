package secret

import (
	"cmp"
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
// The bot it is granted has no use of it until the permission check has
// answered, which is asked with the other bots' keys listed.
func (s *service) Granting(ctx context.Context, id string, grant func(context.Context) error) error {
	uses, turn, granted, err := s.granting(ctx, id, grant)
	if err != nil || len(uses) == 0 {
		return joined(granted, err)
	}
	answers := s.ask(ctx, uses, turn)
	s.step.Lock()
	defer s.step.Unlock()
	s.note(answers)
	return joined(granted, s.syncAfter(ctx, id))
}

// granting is Granting up to the check, and answers what to ask it, why
// the grant failed and why the rest did.
func (s *service) granting(ctx context.Context, id string, grant func(context.Context) error) (uses []use, turn int, granted, err error) {
	s.step.Lock()
	defer s.step.Unlock()
	kept, err := s.repository.Get(ctx, id)
	if err != nil {
		return nil, 0, nil, err
	}
	if kept.Kind == KindOther {
		return nil, 0, nil, ErrNoRoute
	}
	if kept.Kind == KindModel {
		s.listed = false
		if err := s.gateway.UnlistModelKeys(ctx); err != nil {
			return nil, 0, nil, gatewayFailed(err)
		}
	}
	granted = grant(ctx)
	// A grant that failed may have been stored all the same.
	left, err := s.sync(ctx)
	if err != nil {
		return nil, 0, granted, err
	}
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return nil, 0, granted, nil
	}
	if uses, turn, err = s.usesOf(ctx, id); err == nil && len(uses) == 0 {
		err = left[id]
	}
	return uses, turn, granted, err
}

// joined is both errors, and the one there is as it is.
func joined(a, b error) error {
	if a == nil || b == nil {
		return cmp.Or(a, b)
	}
	return errors.Join(a, b)
}

// TakeBack waits for no permission check. The bot's copy goes from the
// gateway at once, and the gateway then refuses a request that needs it.
func (s *service) TakeBack(ctx context.Context, id, bot string) error {
	s.step.Lock()
	defer s.step.Unlock()
	if err := s.grants.Revoke(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id}); err != nil {
		return err
	}
	s.end(id, bot)
	if dropped, err := s.gateway.Drop(ctx, id, bot); dropped && err == nil {
		return nil
	}
	// Another bot's copy left out is no failure of taking this one's back.
	_, err := s.sync(ctx)
	return err
}
