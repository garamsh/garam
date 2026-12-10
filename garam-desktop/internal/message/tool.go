package message

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// UseTool implements Service.
func (s *service) UseTool(ctx context.Context, bot, tool string) error {
	answer, err := s.permission.Check(ctx, bot, permission.ActionToolCall, tool, permission.About{})
	if err != nil {
		return fmt.Errorf("check the call of %q: %w", tool, err)
	}
	switch answer {
	case permission.AnswerAllow:
		return nil
	case permission.AnswerNeedsGrant:
		err := s.repository.Ask(ctx, Request{
			ID: rand.Text(), Principal: bot, Action: permission.ActionToolCall, Resource: tool,
			State: RequestOpen, AskedAt: s.now().UTC(),
		})
		if err != nil {
			return err
		}
		return fmt.Errorf("call %q: %w", tool, ErrNeedsGrant)
	}
	return fmt.Errorf("call %q: %w", tool, ErrDenied)
}

// Requests implements Service.
func (s *service) Requests(ctx context.Context) ([]Request, error) {
	return s.repository.Requests(ctx)
}

// Grant implements Service.
func (s *service) Grant(ctx context.Context, id string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	r, err := s.repository.Request(ctx, id)
	if err != nil {
		return err
	}
	grant := permission.Grant{Principal: r.Principal, Action: r.Action, Resource: r.Resource}
	if err := s.permission.Grant(ctx, grant); err != nil {
		return fmt.Errorf("grant %q to %q: %w", r.Resource, r.Principal, err)
	}
	return s.repository.Answer(ctx, id, RequestGranted)
}

// Decline implements Service.
func (s *service) Decline(ctx context.Context, id string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	if _, err := s.repository.Request(ctx, id); err != nil {
		return err
	}
	return s.repository.Answer(ctx, id, RequestRefused)
}
