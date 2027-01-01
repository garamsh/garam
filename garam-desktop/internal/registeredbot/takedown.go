package registeredbot

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// TakeDown implements Service. A registration whose bot was deleted stays,
// so that a later Sync gives up its seat as the person asked. One bot that
// is not taken off leaves the others taken off, and is named in left.
func (s *service) TakeDown(ctx context.Context, reached bool, ended func(ctx context.Context, bot string) error) (left []string, err error) {
	done, err := s.alone(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	var failed error
	for _, r := range all {
		if r.Bot == "" || r.Gone {
			continue
		}
		if err := s.takeDown(ctx, r, reached, ended); err != nil {
			left = append(left, r.Bot)
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("take the registered bot %q off this PC", r.Name)))
		}
	}
	// A seat whose bot is gone would have it made again of what was
	// chosen.
	return left, errors.Join(failed, s.repository.DropChoices(ctx))
}

func (s *service) takeDown(ctx context.Context, r Registration, reached bool, ended func(context.Context, string) error) error {
	// The bot goes before its record: one without is taken for the
	// person's own.
	if reached {
		if err := s.hub.Remove(ctx, r.Bot); err != nil && !errors.Is(err, participant.ErrUnknown) {
			return err
		}
	}
	// What the bot has beside itself ends once it no longer runs, and
	// before its record, by which a retry finds it.
	if err := ended(ctx, r.Bot); err != nil {
		return err
	}
	if err := s.hub.Untag(ctx, r.Organization, r.Bot); err != nil {
		return err
	}
	delete(s.brought, r.ID)
	return s.repository.Drop(ctx, r.ID)
}
