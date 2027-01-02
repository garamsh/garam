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

// ReachInTask implements Service.
func (s *service) ReachInTask(ctx context.Context, bot, task, to string) (bool, error) {
	recipient, err := s.participants.Resolve(ctx, to)
	if err != nil {
		return false, errorx.Wrap(err, fmt.Sprintf("find %q", to))
	}

	s.deciding.Lock()
	defer s.deciding.Unlock()

	about, err := s.turnAbout(ctx, bot, task)
	if err != nil {
		return false, err
	}
	answer, err := s.permission.Check(ctx, bot, permission.ActionMailSend, recipient.ID, about)
	if err != nil {
		return false, errorx.Wrap(err, fmt.Sprintf("check the reach of %q", to))
	}
	if answer != permission.AnswerAllow && answer != permission.AnswerNeedsGrant {
		return false, errorx.Wrap(ErrDenied, fmt.Sprintf("reach %q in a task", to))
	}
	if err := s.repository.AddTaskSend(ctx, bot, s.now().UTC()); err != nil {
		return false, err
	}
	return answer == permission.AnswerNeedsGrant, nil
}

// turnAbout is what the turn task of bot's says about a send of it that
// is no message: whether it began or is marked outside.
func (s *service) turnAbout(ctx context.Context, bot, task string) (permission.About, error) {
	running, err := s.inHand(ctx, bot, task, "reach")
	if err != nil {
		return permission.About{}, err
	}
	begun, err := s.repository.BegunOutside(ctx, running.Message.Chain)
	if err != nil {
		return permission.About{}, err
	}
	return permission.About{Chain: permission.Chain{BegunOutside: begun}}, nil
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
