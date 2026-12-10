package message

import (
	"context"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Held implements Service.
func (s *service) Held(ctx context.Context) ([]Message, error) {
	return s.repository.Held(ctx)
}

// Approve implements Service. An approved chat to a bot wakes it only
// while its chain allows one more wake.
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
		return fmt.Errorf("find the recipient %q: %w", m.Recipient, err)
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
			return fmt.Errorf("check the wake of %q: %w", bot, err)
		}
		// needs-grant is what the owner's approval answers.
		if answer == permission.AnswerDeny {
			return fmt.Errorf("wake %q: %w", bot, ErrDenied)
		}
	}
	if forGood {
		action, err := action(m.Kind)
		if err != nil {
			return err
		}
		grant := permission.Grant{Principal: m.Sender, Action: action, Resource: m.Recipient}
		if err := s.permission.Grant(ctx, grant); err != nil {
			return fmt.Errorf("grant %s to %q: %w", action, m.Sender, err)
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
