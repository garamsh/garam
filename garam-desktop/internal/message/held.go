package message

import (
	"context"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Held implements Service.
func (s *service) Held(ctx context.Context) ([]Message, error) {
	return s.repository.Held(ctx)
}

// Approve implements Service. An approved chat to a bot, a hand-off's
// included, wakes it only while its chain allows one more wake.
func (s *service) Approve(ctx context.Context, id string, forGood bool) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	m, err := s.repository.Message(ctx, id)
	if err != nil {
		return err
	}
	if m.State != StateHeld {
		return ErrUnknown
	}
	recipient, err := s.participants.Resolve(ctx, m.Recipient)
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("find the recipient %q", m.Recipient))
	}
	bot := woken(m, recipient)
	if bot != "" {
		// A mail was counted against its limit when it was held; a wake
		// is counted only now.
		about, err := s.about(ctx, m)
		if err != nil {
			return err
		}
		answer, err := s.permission.Check(ctx, m.Sender, permission.ActionWake, bot, about)
		if err != nil {
			return errorx.Wrap(err, fmt.Sprintf("check the wake of %q", bot))
		}
		// needs-grant is what the owner's approval answers.
		if answer == permission.AnswerDeny {
			return errorx.Wrap(ErrDenied, fmt.Sprintf("wake %q", bot))
		}
	}
	if forGood {
		action, err := granted(m)
		if err != nil {
			return err
		}
		grant := permission.Grant{Principal: m.Sender, Action: action, Resource: m.Recipient}
		if err := s.permission.Grant(ctx, grant); err != nil {
			return errorx.Wrap(err, fmt.Sprintf("grant %s to %q", action, m.Sender))
		}
	}
	released, err := s.repository.Release(ctx, id, bot)
	if err == nil && !released {
		err = ErrUnknown
	}
	return err
}

// Refuse implements Service.
func (s *service) Refuse(ctx context.Context, id string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	refused, err := s.repository.Refuse(ctx, id)
	if err == nil && !refused {
		err = ErrUnknown
	}
	return err
}

// granted is the action approving m for good grants its sender: a
// hand-off's is the wake, which a chat's grant does not cover.
func granted(m Message) (permission.Action, error) {
	if m.Item != "" {
		return permission.ActionWake, nil
	}
	return action(m.Kind)
}
