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

// Approve implements Service. What is held is never the owner's, so it
// wakes nobody: only the owner's chat does (ADR-0321).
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
	released, err := s.repository.Release(ctx, id)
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

// granted is the action approving m for good grants its sender.
func granted(m Message) (permission.Action, error) {
	return action(m.Kind)
}
