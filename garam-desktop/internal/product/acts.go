package product

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// allow answers nil where actor may act as one of those: the owner acts
// on everything, and anyone else as one of those or as the lead of one
// that is a group. Those are a product's manager and, for an item, its
// process's owner.
func (s *service) allow(ctx context.Context, actor string, those ...string) error {
	if err := s.actor(ctx, actor); err != nil {
		return err
	}
	if actor == participant.OwnerID {
		return nil
	}
	for _, id := range those {
		p, err := s.participants.Resolve(ctx, id)
		if errors.Is(err, participant.ErrUnknown) {
			continue
		}
		if err != nil {
			return errorx.Wrap(err, fmt.Sprintf("find who %q is", id))
		}
		if p.ID == actor {
			return nil
		}
	}
	return fmt.Errorf("%w: %q is neither", ErrNotAllowed, actor)
}

// actor answers nil where id is a participant, not a group.
func (s *service) actor(ctx context.Context, id string) error {
	p, err := s.participants.Resolve(ctx, id)
	if errors.Is(err, participant.ErrUnknown) {
		return fmt.Errorf("%w: %q is none", ErrActor, id)
	}
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("find the actor %q", id))
	}
	// A group resolves to its lead, which is not who acts.
	if p.ID != id {
		return fmt.Errorf("%w: %q is a group", ErrActor, id)
	}
	return nil
}

// resolves answers nil where id is a participant or a group, and
// invalid wrapped otherwise.
func (s *service) resolves(ctx context.Context, id string, invalid error) error {
	if id == "" {
		return invalid
	}
	_, err := s.participants.Resolve(ctx, id)
	if errors.Is(err, participant.ErrUnknown) {
		return fmt.Errorf("%w: %q is none", invalid, id)
	}
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("find %q", id))
	}
	return nil
}
