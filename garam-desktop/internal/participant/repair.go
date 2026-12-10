package participant

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/lib/errorx"
)

// Repair declares each Bot a creation kept and did not declare. It
// removes no participant but one whose name another Bot has taken, and
// only after its pending Bot has moved to a free identifier.
func (s *service) Repair(ctx context.Context) (err error) {
	// The lock keeps a Bot that is being declared from being read as
	// one a creation left behind.
	unlock, err := s.repository.Lock(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	pending, err := s.repository.Pending(ctx)
	if err != nil {
		return err
	}
	for _, d := range pending {
		if repairErr := s.repair(ctx, d); repairErr != nil {
			err = errors.Join(err, errorx.Wrap(repairErr, fmt.Sprintf("repair the bot %q", d.Name)))
		}
	}
	return err
}

func (s *service) repair(ctx context.Context, d Declaration) error {
	settled, err := s.settle(ctx, d)
	if err != nil || settled {
		return err
	}
	return s.replace(ctx, d)
}

// settle declares the pending Bot d and forgets that it was pending. It
// reports false where a Bot that is not its own holds its name.
func (s *service) settle(ctx context.Context, d Declaration) (bool, error) {
	switch err := s.bots.Declare(ctx, d); {
	case errors.Is(err, ErrTaken):
		held, err := s.bots.Holds(ctx, d)
		if err != nil || !held {
			return false, err
		}
	case err != nil:
		return false, err
	}
	return true, s.repository.Declared(ctx, d.Name)
}

// replace moves the pending Bot of d to a free identifier and removes
// the participant left without one. The move comes first and is one
// step, so that however it is interrupted, the next start declares the
// same Bot. A participant that cannot be removed, as one a message
// names, stays and is reported.
func (s *service) replace(ctx context.Context, d Declaration) error {
	p, err := s.repository.Get(ctx, d.Name)
	if err != nil {
		return err
	}
	base, from := Slug(p.Name, "bot"), d.Name
	var kept error
	for n := 1; n <= suffixes; n++ {
		p.ID = Suffixed(base, n)
		if p.ID == OwnerID || p.ID == d.Name {
			continue
		}
		next := d
		next.Name = p.ID
		err := s.repository.Redeclare(ctx, from, p, next)
		if errors.Is(err, ErrTaken) {
			continue
		}
		if err != nil {
			return errors.Join(kept, err)
		}
		if err := s.repository.Remove(ctx, from); err != nil {
			kept = errors.Join(kept, err)
		}
		from = p.ID
		if settled, err := s.settle(ctx, next); err != nil || settled {
			return errors.Join(kept, err)
		}
	}
	return errors.Join(kept, fmt.Errorf("no identifier is free for %q: %w", p.Name, ErrTaken))
}
