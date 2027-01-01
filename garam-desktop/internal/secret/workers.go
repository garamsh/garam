package secret

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Sides answers the workers that have a turn in hand. It is called while
// a step of the secrets is held, so it calls nothing of Service.
type Sides interface {
	InHand(ctx context.Context) ([]SideUse, error)
}

// SideUse is a worker with a turn in hand: Side is its name, Bot that of
// the bot it works for, and Secrets the identifiers of those picked for
// it.
type SideUse struct {
	Side, Bot string
	Secrets   []string
}

// Picked is a secret picked for a worker, as the worker's record keeps
// it: its identifier and name, and nothing of its value.
type Picked struct{ ID, Name string }

var (
	// ErrPickNotHeld is a name picked for a worker that names no HTTP
	// secret the bot is given.
	ErrPickNotHeld = errorx.New(errorx.KindNotFound, "you are given no http secret of that name")
	// ErrPickKeptFromWorkers is a secret picked for a worker whose switch
	// "Give to workers too" is off.
	ErrPickKeptFromWorkers = errorx.New(errorx.KindPermissionDenied, "the owner keeps that secret from your workers")
	// ErrPickNotAllowed is a secret picked for a worker that the
	// permission check refuses the bot now.
	ErrPickNotAllowed = errorx.New(errorx.KindPermissionDenied, "you are not allowed that secret now")
	// ErrPickAmbiguous is a name picked for a worker that several secrets
	// bear.
	ErrPickAmbiguous = errorx.New(errorx.KindFailedPrecondition, "several of your secrets bear that name; ask the owner to rename one")
)

// PickForWorker implements Service.
func (s *service) PickForWorker(ctx context.Context, bot string, names []string) ([]Picked, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	picked, seen := []Picked{}, map[string]bool{}
	on, err := s.GrantedToWorkers(ctx, bot)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if seen[name] {
			continue
		}
		seen[name] = true
		var found []Secret
		for _, k := range on {
			if k.Name == name {
				found = append(found, k)
			}
		}
		if len(found) > 1 {
			return nil, errorx.Wrap(ErrPickAmbiguous, name)
		}
		if len(found) == 1 {
			picked = append(picked, Picked{ID: found[0].ID, Name: name})
			continue
		}
		why, err := s.whyNotPicked(ctx, bot, name, all)
		if err != nil {
			return nil, err
		}
		return nil, errorx.Wrap(why, name)
	}
	return picked, nil
}

// whyNotPicked is why name, which GrantedToWorkers has no secret of, is
// not picked for a worker of bot, of the secrets all.
func (s *service) whyNotPicked(ctx context.Context, bot, name string, all []Secret) (error, error) {
	why := ErrPickNotHeld
	for _, k := range all {
		if k.Kind != KindHTTP || k.Name != name {
			continue
		}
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
			return ErrPickKeptFromWorkers, nil
		}
		why = ErrPickNotAllowed
	}
	return why, nil
}

// lendable answers, by a bot's use of a secret, the workers it lends the
// secret to now: those with a turn in hand that picked it, where its
// switch for the bot is on. Whether the bot holds the secret and is
// allowed it now is the caller's to tell. It answers the workers with a
// turn in hand too. s.step is held.
func (s *service) lendable(ctx context.Context) (map[use][]string, []SideUse, error) {
	if s.sides == nil {
		return nil, nil, nil
	}
	sides, err := s.sides.InHand(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("the workers with a turn in hand: %w", err)
	}
	sides = slices.SortedFunc(slices.Values(sides), func(a, b SideUse) int { return strings.Compare(a.Side, b.Side) })
	lent := map[use][]string{}
	for _, side := range sides {
		for _, id := range slices.Compact(slices.Sorted(slices.Values(side.Secrets))) {
			off, err := s.repository.KeptFromWorkers(ctx, id)
			if err != nil {
				return nil, nil, err
			}
			if !slices.Contains(off, side.Bot) {
				u := use{bot: side.Bot, secret: id}
				lent[u] = append(lent[u], side.Side)
			}
		}
	}
	return lent, sides, nil
}

// sidesByBot are the errands' bots and the workers of sides, by the bot
// each works for.
func (s *service) sidesByBot(ctx context.Context, sides []SideUse) (map[string][]string, error) {
	all := map[string][]string{}
	if s.errands != nil {
		errands, err := s.errands(ctx)
		if err != nil {
			return nil, err
		}
		maps.Copy(all, errands)
	}
	for _, side := range sides {
		all[side.Bot] = append(slices.Clip(all[side.Bot]), side.Side)
	}
	return all, nil
}

// dropLent takes the copies of the secret id the workers of bot were
// given out of the gateway at once. s.step is held.
func (s *service) dropLent(ctx context.Context, id, bot string) error {
	var failed []error
	for u := range s.given {
		if u.secret != id || s.leads[u.bot] != bot {
			continue
		}
		if _, err := s.gateway.Drop(ctx, u.secret, u.bot); err != nil {
			failed = append(failed, gatewayFailed(err))
			continue
		}
		delete(s.given, u)
	}
	return errors.Join(failed...)
}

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
	s.step.Lock()
	defer s.step.Unlock()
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
	if err := s.repository.SetForWorkers(ctx, id, bot, on); err != nil || s.sides == nil {
		return err
	}
	// A worker with a turn in hand has the change at once.
	var dropErr error
	if !on {
		dropErr = s.dropLent(ctx, id, bot)
	}
	_, err = s.sync(ctx)
	if !on && dropErr == nil && errors.Is(err, ErrKeyringLocked) {
		return nil
	}
	return err
}
