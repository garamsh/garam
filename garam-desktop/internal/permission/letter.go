package permission

import (
	"context"
	"fmt"
)

// WithIsolation has a letter between the owner's bots go with no allow
// where isolated says its recipient runs isolated now. Without it, or
// where it says no or does not know, the letter waits for the owner's
// grant (ADR-0453); one that already waits for its hour goes on waiting
// while it does not know.
func WithIsolation(isolated func(ctx context.Context, bot string) (on, known bool)) Option {
	return func(s *service) { s.isolated = isolated }
}

// WithAskers has what a bot sends one that runs without isolation go with
// no allow where listed says the recipient's owner put the sender on the
// list of the bots that may ask it (ADR-0451 decision 13).
func WithAskers(listed func(ctx context.Context, bot, asker string) (bool, error)) Option {
	return func(s *service) { s.listed = listed }
}

// asker says whether what from sends to needs no allow because to runs
// without isolation and from may ask it: two bots of the owner's own,
// registered with no organization, and nothing that began or is marked
// outside.
func (s *service) asker(ctx context.Context, from, to string, about About) (bool, error) {
	if about.Outside || about.Chain.BegunOutside || s.listed == nil || s.isolated == nil {
		return false, nil
	}
	if on, known := s.isolated(ctx, to); on || !known {
		return false, nil
	}
	if own, err := s.unregistered(ctx, from, to); err != nil || !own {
		return false, err
	}
	listed, err := s.listed(ctx, to, from)
	if err != nil {
		return false, fmt.Errorf("read who may ask %q: %w", to, err)
	}
	return listed, nil
}

// unregistered says whether no organization registered either bot.
func (s *service) unregistered(ctx context.Context, bots ...string) (bool, error) {
	if s.registrations == nil {
		return true, nil
	}
	for _, bot := range bots {
		standing, _, err := s.registrations.Standing(ctx, bot)
		if err != nil {
			return false, fmt.Errorf("read the registration of %q: %w", bot, err)
		}
		if standing != StandingNone {
			return false, nil
		}
	}
	return true, nil
}

// letterGoes says whether what the bot from sends the bot to needs no
// allow of the owner's: a letter, between two bots that are the owner's
// own and registered with no organization, from work that did not begin
// outside, to an isolated bot, in a direction the owner never refused.
// unsure says that only whether the recipient runs isolated is missing.
func (s *service) letterGoes(ctx context.Context, from, to string, about About) (goes, unsure bool, err error) {
	if !about.Letter || about.Chain.BegunOutside || s.isolated == nil {
		return false, false, nil
	}
	if own, err := s.unregistered(ctx, from, to); err != nil || !own {
		return false, false, err
	}
	refused, err := s.history.RefusedMail(ctx, from, to)
	if err != nil {
		return false, false, fmt.Errorf("read what was refused from %q to %q: %w", from, to, err)
	}
	if refused {
		return false, false, nil
	}
	on, known := s.isolated(ctx, to)
	return on && known, !known, nil
}
