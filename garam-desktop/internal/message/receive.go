package message

import (
	"context"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// ErrNotCorrespondent is mail received from a participant that is a bot
// or the owner, which send mail by Send and its checks.
var ErrNotCorrespondent = errorx.NewWithCode(errorx.KindInvalidArgument, "message.not_correspondent",
	"only a correspondent's mail is received without the hub's checks", nil)

// Receive implements Service.
func (s *service) Receive(ctx context.Context, bot, correspondent, body, standing string) (Message, error) {
	if !s.Fits(body) {
		return Message{}, ErrBody
	}
	from, err := s.participants.Resolve(ctx, correspondent)
	if err != nil {
		return Message{}, errorx.Wrap(err, fmt.Sprintf("find the correspondent %q", correspondent))
	}
	if from.Kind != participant.KindPerson || from.ID == participant.OwnerID || from.ID != correspondent {
		return Message{}, ErrNotCorrespondent
	}
	to, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return Message{}, errorx.Wrap(err, fmt.Sprintf("find the recipient %q", bot))
	}
	if to.Kind != participant.KindBot || to.ID != bot {
		return Message{}, ErrNotCorrespondent
	}
	m := s.message(KindMail, from.ID, to.ID, body, "")
	// Only an organization's carrier brings mail here.
	m.Standing, m.ForOrganization = standingOf(standing), true
	m.Marks = MarkOutside
	return m, s.repository.Add(ctx, m, "")
}
