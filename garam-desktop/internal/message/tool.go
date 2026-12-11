package message

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// UseTool implements Service.
func (s *service) UseTool(ctx context.Context, bot, tool string) error {
	answer, err := s.permission.Check(ctx, bot, permission.ActionToolCall, tool, permission.About{})
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("check the call of %q", tool))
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
		return errorx.Wrap(ErrNeedsGrant, fmt.Sprintf("call %q", tool))
	}
	return errorx.Wrap(ErrDenied, fmt.Sprintf("call %q", tool))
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
		return errorx.Wrap(err, fmt.Sprintf("grant %q to %q", r.Resource, r.Principal))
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

// DeclineAll implements Service.
func (s *service) DeclineAll(ctx context.Context, action permission.Action, resource string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	return s.repository.AnswerAll(ctx, action, resource, RequestRefused)
}
