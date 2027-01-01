package secret

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// GrantedToWorkers implements Service.
func (s *service) GrantedToWorkers(ctx context.Context, bot string) ([]Secret, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	granted := []Secret{}
	for _, k := range kept {
		if k.Kind != KindHTTP {
			continue
		}
		// The switch is read before the grant: one taken back in between
		// takes the switch with it, and read last it would say on.
		off, err := s.repository.KeptFromWorkers(ctx, k.ID)
		if err != nil {
			return nil, err
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(bots, bot) {
			continue
		}
		if slices.Contains(off, bot) {
			continue
		}
		if s.allowed != nil {
			// What the bot is not allowed now, its workers are not given.
			ok, _, err := s.allowed(ctx, bot, k.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		granted = append(granted, k)
	}
	return granted, nil
}

// SetForWorkers implements Service.
func (s *service) SetForWorkers(ctx context.Context, id, bot string, on bool) error {
	kept, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if kept.Kind != KindHTTP {
		return ErrNoSwitch
	}
	bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, id)
	if err != nil {
		return err
	}
	if !slices.Contains(bots, bot) {
		return permission.ErrNotGiven
	}
	return s.repository.SetForWorkers(ctx, id, bot, on)
}
