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
	return s.use(ctx, bot, permission.ActionToolCall, tool, "call")
}

// UseSecret implements Service.
func (s *service) UseSecret(ctx context.Context, bot, secret string) error {
	return s.use(ctx, bot, permission.ActionSecretUse, secret, "use")
}

// ReachSite implements Service.
func (s *service) ReachSite(ctx context.Context, bot, host string) error {
	return s.use(ctx, bot, permission.ActionSiteReach, host, "reach")
}

// Reach implements Service.
func (s *service) Reach(ctx context.Context, bot, to string) error {
	recipient, err := s.participants.Resolve(ctx, to)
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("find %q", to))
	}
	return s.use(ctx, bot, permission.ActionMailSend, recipient.ID, "reach")
}

// use checks bot's action on resource, and asks the owner for the
// grant it needs. verb names the action in an error.
func (s *service) use(ctx context.Context, bot string, action permission.Action, resource, verb string) error {
	answer, err := s.permission.Check(ctx, bot, action, resource, permission.About{})
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("check the %s of %q", verb, resource))
	}
	switch answer {
	case permission.AnswerAllow:
		return nil
	case permission.AnswerNeedsGrant:
		err := s.repository.Ask(ctx, Request{
			ID: rand.Text(), Principal: bot, Action: action, Resource: resource,
			State: RequestOpen, AskedAt: s.now().UTC(),
		})
		if err != nil {
			return err
		}
		return errorx.Wrap(ErrNeedsGrant, fmt.Sprintf("%s %q", verb, resource))
	}
	return errorx.Wrap(ErrDenied, fmt.Sprintf("%s %q%s", verb, resource, s.why(ctx, bot, action, resource)))
}

// why is the organization's reason for a denial, as ": reason", and
// empty where the denial is the PC's own.
func (s *service) why(ctx context.Context, bot string, action permission.Action, resource string) string {
	reason, err := s.permission.Denial(ctx, bot, action, resource)
	if err != nil || reason == "" {
		return ""
	}
	return ": " + reason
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
