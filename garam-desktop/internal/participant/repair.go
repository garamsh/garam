package participant

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/lib/errorx"
)

// Repair declares each Bot a creation kept and did not declare. It
// removes no participant but one whose name another Bot has taken, and
// only after the bot is created again under a free identifier.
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
	switch err := s.bots.Declare(ctx, d); {
	case errors.Is(err, ErrTaken):
		held, err := s.bots.Holds(ctx, d)
		if err != nil {
			return err
		}
		if !held {
			return s.replace(ctx, d)
		}
	case err != nil:
		return err
	}
	return s.repository.Declared(ctx, d.Name)
}

// replace creates the bot of d again, since a Bot that is not its own
// holds its name, and then removes the participant that has none.
func (s *service) replace(ctx context.Context, d Declaration) error {
	p, err := s.repository.Get(ctx, d.Name)
	if err != nil {
		return err
	}
	if _, err := s.create(ctx, NewBot{
		Name: p.Name, Role: p.Role, SOUL: p.SOUL, Harness: d.Harness,
		Internet: d.Internet, Size: d.Size, SessionFiles: d.SessionFiles,
	}); err != nil {
		return err
	}
	// Forgotten first: a participant that cannot be removed, as one a
	// message names, must not be created again at every start.
	if err := s.repository.Declared(ctx, d.Name); err != nil {
		return err
	}
	return s.repository.Remove(ctx, d.Name)
}
