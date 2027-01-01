package secret

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Give refuses a secret of KindOther before it grants anything, so no
// bot is given a secret that no route reaches it with.
func (s *service) Give(ctx context.Context, id, bot string) error {
	return s.Granting(ctx, id, func(ctx context.Context) error {
		return s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id})
	})
}

// GiveWhole implements Service.
func (s *service) GiveWhole(ctx context.Context, id, bot string) error {
	held, err := s.grants.Principals(ctx, permission.ActionSecretUse, id)
	if err != nil {
		return err
	}
	var unstored error
	err = s.Granting(ctx, id, func(ctx context.Context) error {
		unstored = s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id})
		return unstored
	})
	failed := unstored != nil || errors.Is(err, ErrGateway) || errors.Is(err, ErrNoKeyring) ||
		errors.Is(err, ErrKeyringLocked) || errors.Is(err, ErrKeyring)
	if !failed || slices.Contains(held, bot) {
		return err
	}
	return joined(err, s.TakeBack(context.WithoutCancel(ctx), id, bot))
}

// Granting has the model keys count as listed no more before one is
// granted, so that no bot is run on the owner's login in place of it.
// The bot it is granted has no use of it until the permission check has
// answered, which is asked with the other bots' keys listed.
func (s *service) Granting(ctx context.Context, id string, grant func(context.Context) error) error {
	q, granted, err := s.granting(ctx, id, grant)
	if err != nil {
		return joined(granted, err)
	}
	for _, uses := range [][]use{q.near, q.far} {
		if len(uses) == 0 {
			continue
		}
		var left LeftOut
		if left, err = s.askAndSync(ctx, uses, q.turn, false); err == nil {
			err = left[id]
		}
	}
	return joined(granted, err)
}

// granting is Granting up to the check, and answers what to ask it, why
// the grant failed and why the rest did.
func (s *service) granting(ctx context.Context, id string, grant func(context.Context) error) (q questions, granted, err error) {
	s.step.Lock()
	defer s.step.Unlock()
	kept, err := s.repository.Get(ctx, id)
	if err != nil {
		return q, nil, err
	}
	if kept.Kind == KindOther {
		return q, nil, ErrNoRoute
	}
	if kept.Kind == KindModel {
		s.listed = false
		if err := s.gateway.UnlistModelKeys(ctx); err != nil {
			return q, nil, gatewayFailed(err)
		}
	}
	granted = grant(ctx)
	// A grant that failed may have been stored all the same.
	left, err := s.sync(ctx)
	if err != nil {
		return q, granted, err
	}
	if ready, err := s.gateway.Ready(ctx); err != nil || !ready {
		return q, granted, nil
	}
	if q, err = s.questionsOf(ctx, id); err == nil && len(q.near)+len(q.far) == 0 {
		err = left[id]
	}
	return q, granted, err
}

// joined is both errors, and the one there is as it is.
func joined(a, b error) error {
	if a == nil || b == nil {
		return cmp.Or(a, b)
	}
	return errors.Join(a, b)
}

// TakeAllBack goes on past a secret it could not take back.
func (s *service) TakeAllBack(ctx context.Context, bot string) error {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, k := range kept {
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err == nil && slices.Contains(bots, bot) {
			err = s.TakeBack(ctx, k.ID, bot)
		}
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// ForgetGrants implements Service. It goes on past a secret it could not
// take back.
func (s *service) ForgetGrants(ctx context.Context, bot string) error {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	s.step.Lock()
	defer s.step.Unlock()
	var failed []error
	for _, k := range kept {
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err == nil && slices.Contains(bots, bot) {
			err = s.grants.Revoke(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: k.ID})
			if err == nil {
				s.end(k.ID, bot)
				delete(s.given, use{bot: bot, secret: k.ID})
			}
		}
		failed = append(failed, err)
	}
	return errors.Join(failed...)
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
	dropped, dropErr := s.gateway.Drop(ctx, id, bot)
	// What the bot's workers were lent of it goes with it.
	lentErr := s.dropLent(ctx, id, bot)
	if dropped && dropErr == nil {
		delete(s.given, use{bot: bot, secret: id})
		if lentErr == nil {
			return nil
		}
	}
	if dropErr != nil {
		// The sync takes it out, and is tried again until it did.
		s.given[use{bot: bot, secret: id}] = true
	}
	dropErr = joined(dropErr, lentErr)
	// Another bot's copy left out is no failure of taking this one's back,
	// nor is a locked keyring where this app gave the gateway no copy yet:
	// Drop then had it forget all that it held.
	_, err := s.sync(ctx)
	if dropErr == nil && errors.Is(err, ErrKeyringLocked) && !errors.Is(err, errStayed) {
		return nil
	}
	return err
}
