package permission

import (
	"context"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Standing is where a bot stands with an organization it is registered
// with.
type Standing string

// The standings of a bot.
const (
	// StandingNone is a bot of the owner's, registered with none.
	StandingNone Standing = ""
	// StandingActive is a bot whose registration is active.
	StandingActive Standing = "active"
	// StandingEnded is a bot made for a registration and not yet
	// contained, which sends and is sent nothing.
	StandingEnded Standing = "ended"
	// StandingLeft is a bot whose registration ended. It is its owner's
	// to talk with, and no other bot or organization reaches it.
	StandingLeft Standing = "left"
)

// Registrations answers a bot's standing, and for an active one the
// participant standing for its organization's members.
type Registrations interface {
	Standing(ctx context.Context, bot string) (standing Standing, correspondent string, err error)
}

// WithRegistrations has the PC's rule for a chat, a mail or a wake keep
// a registered bot to its organization's channel (bot ADR 0084).
func WithRegistrations(r Registrations) Option {
	return func(s *service) { s.registrations = r }
}

// registeredRefuses says a chat, a mail or a wake from one participant
// to another is refused for the standing of a registered bot in it. A
// registered bot sends only to the participant standing for its
// organization's members and is sent to only by that participant and
// by the owner, whom the owner's rule lets send to any bot; a bot whose
// registration ended sends to and is sent by its owner alone. The
// organization's own
// decision on what its members send is made by its server, where that
// mail crosses (ADR-0255), so nothing here asks it, and no rule of an
// organization reaches a second bot on this PC because the rule allows
// none, as sharing the PC allows nothing (ADR-0321). A standing the PC cannot read is an error, which refuses.
func (s *service) registeredRefuses(ctx context.Context, from, to participant.Participant) (bool, error) {
	if s.registrations == nil {
		return false, nil
	}
	fromStanding, fromChannel, err := s.registrations.Standing(ctx, from.ID)
	if err != nil {
		return false, fmt.Errorf("read the registration of %q: %w", from.ID, err)
	}
	toStanding, toChannel, err := s.registrations.Standing(ctx, to.ID)
	if err != nil {
		return false, fmt.Errorf("read the registration of %q: %w", to.ID, err)
	}
	switch {
	case fromStanding == StandingEnded || toStanding == StandingEnded:
		return true, nil
	case fromStanding == StandingLeft:
		return to.ID != participant.OwnerID, nil
	case toStanding == StandingLeft:
		return from.ID != participant.OwnerID, nil
	case fromStanding == StandingActive:
		return to.ID != fromChannel, nil
	case toStanding == StandingActive:
		return from.ID != participant.OwnerID && from.ID != toChannel, nil
	}
	return false, nil
}
