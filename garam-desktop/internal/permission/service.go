package permission

import (
	"context"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
)

// mailWindow is the hour the mail limit counts over.
const mailWindow = time.Hour

// Service is the Checker and what the owner changes about it.
type Service interface {
	// Grantable answers g as it would be kept, where it may be given now.
	Grantable(ctx context.Context, g Grant) (Grant, error)
	Checker
	// Grant keeps a standing grant. A group in it, other than as a
	// connector or a secret, is its lead.
	Grant(ctx context.Context, g Grant) error
	// Revoke takes a standing grant back, resolved as Grant resolves
	// it. A grant not kept is no error.
	Revoke(ctx context.Context, g Grant) error
	// RevokeAll takes back every grant of action on resource.
	RevokeAll(ctx context.Context, action Action, resource string) error
	// Principals answers who holds a grant of action on resource.
	Principals(ctx context.Context, action Action, resource string) ([]string, error)
	// SetAsks sets whether the holder of the grant g of a connector
	// asks before a call of it that is no certain read. It answers
	// ErrNoValue for a bot that does not run isolated and ErrNotGiven
	// where g is not kept.
	SetAsks(ctx context.Context, g Grant, asks bool) error
	// Asking answers who holds a grant of action on resource and asks
	// first.
	Asking(ctx context.Context, action Action, resource string) ([]string, error)
	// Settings answers the settings.
	Settings(ctx context.Context) (Settings, error)
	// SetSettings changes the settings.
	SetSettings(ctx context.Context, s Settings) error
}

type service struct {
	repository   Repository
	participants Participants
	history      History
	// isolated says whether a bot runs isolated; nil says none does.
	isolated func(ctx context.Context, bot string) (on, known bool)
	// listed says whether a bot is on another's list; nil says none is.
	listed        func(ctx context.Context, bot, asker string) (bool, error)
	now           func() time.Time
	organizations orgpolicy.Service
	registrations Registrations
	modelKey      func(ctx context.Context, secret string) (bool, error)
}

// Option changes what NewService makes.
type Option func(*service)

// WithOrganizations puts the decision of the organization a bot is
// registered with over the PC's rules for the bot's tools, sites and secrets:
// an organization's deny turns an allow or a needed grant into a deny,
// and its allow lifts no deny of the PC's.
func WithOrganizations(o orgpolicy.Service) Option {
	return func(s *service) { s.organizations = o }
}

// NewService returns the Service over repository, asking participants
// and history for the facts of a check.
func NewService(
	repository Repository, participants Participants, history History, now func() time.Time, options ...Option,
) Service {
	s := &service{repository: repository, participants: participants, history: history, now: now}
	for _, option := range options {
		option(s)
	}
	return s
}

func (s *service) Grant(ctx context.Context, g Grant) error {
	g, err := s.Grantable(ctx, g)
	if err != nil {
		return err
	}
	return s.repository.AddGrant(ctx, g)
}

func (s *service) Revoke(ctx context.Context, g Grant) error {
	g, err := s.resolve(ctx, g)
	if err != nil {
		return err
	}
	return s.repository.RemoveGrant(ctx, g)
}

func (s *service) RevokeAll(ctx context.Context, action Action, resource string) error {
	if !action.valid() {
		return ErrAction
	}
	return s.repository.RemoveGrantsOn(ctx, action, resource)
}

func (s *service) SetAsks(ctx context.Context, g Grant, asks bool) error {
	g, err := s.resolve(ctx, g)
	if err != nil {
		return err
	}
	if g.Action != ActionToolCall {
		return ErrAction
	}
	if s.isolated != nil {
		if on, known := s.isolated(ctx, g.Principal); !on || !known {
			return ErrNoValue
		}
	}
	return s.repository.SetAsks(ctx, g, asks)
}

func (s *service) Asking(ctx context.Context, action Action, resource string) ([]string, error) {
	if !action.valid() {
		return nil, ErrAction
	}
	return s.repository.Asking(ctx, action, resource)
}

func (s *service) Principals(ctx context.Context, action Action, resource string) ([]string, error) {
	if !action.valid() {
		return nil, ErrAction
	}
	return s.repository.Principals(ctx, action, resource)
}

// resolve names g's principal, and its recipient other than a
// connector or a secret, by the participant a group resolves to.
func (s *service) resolve(ctx context.Context, g Grant) (Grant, error) {
	principal, err := s.participants.Resolve(ctx, g.Principal)
	if err != nil {
		return Grant{}, fmt.Errorf("grant to %q: %w", g.Principal, err)
	}
	g.Principal = principal.ID
	switch g.Action {
	case ActionChatSend, ActionMailSend, ActionWake:
		recipient, err := s.participants.Resolve(ctx, g.Resource)
		if err != nil {
			return Grant{}, fmt.Errorf("grant on %q: %w", g.Resource, err)
		}
		g.Resource = recipient.ID
	case ActionToolCall, ActionSecretUse:
	default:
		return Grant{}, ErrAction
	}
	return g, nil
}

func (s *service) Settings(ctx context.Context) (Settings, error) {
	return s.repository.Settings(ctx)
}

func (s *service) SetSettings(ctx context.Context, settings Settings) error {
	if settings.MailsPerHour < 0 || settings.WakeDepth < 0 || settings.Wakes < 0 {
		return ErrLimit
	}
	return s.repository.SetSettings(ctx, settings)
}

// Grantable implements Service.
func (s *service) Grantable(ctx context.Context, g Grant) (Grant, error) {
	g, err := s.resolve(ctx, g)
	if err != nil {
		return Grant{}, err
	}
	refused, err := s.withheld(ctx, g.Principal, g.Action, g.Resource)
	if err == nil && refused {
		err = ErrRegistered
	}
	return g, err
}
