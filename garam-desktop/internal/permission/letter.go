package permission

import (
	"context"
	"fmt"
)

// WithIsolation has a letter between the owner's bots go with no allow
// where isolated says its recipient runs isolated now. Without it, or
// where it says no, the letter waits for the owner's grant (ADR-0453).
func WithIsolation(isolated func(ctx context.Context, bot string) bool) Option {
	return func(s *service) { s.isolated = isolated }
}

// letterGoes says whether what the bot from sends the bot to needs no
// allow of the owner's: a letter, between two bots that are the owner's
// own and registered with no organization, from work that did not begin
// outside, to an isolated bot, in a direction the owner never refused.
func (s *service) letterGoes(ctx context.Context, from, to string, about About) (bool, error) {
	if !about.Letter || about.Chain.BegunOutside || s.isolated == nil {
		return false, nil
	}
	if s.registrations != nil {
		for _, bot := range []string{from, to} {
			standing, _, err := s.registrations.Standing(ctx, bot)
			if err != nil {
				return false, fmt.Errorf("read the registration of %q: %w", bot, err)
			}
			if standing != StandingNone {
				return false, nil
			}
		}
	}
	refused, err := s.history.RefusedMail(ctx, from, to)
	if err != nil {
		return false, fmt.Errorf("read what was refused from %q to %q: %w", from, to, err)
	}
	return !refused && s.isolated(ctx, to), nil
}
