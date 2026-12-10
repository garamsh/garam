package permission

import (
	"context"
	"fmt"
	"time"
)

// mailWindow is the hour the mail limit counts over.
const mailWindow = time.Hour

// Service is the Checker and what the owner changes about it.
type Service interface {
	Checker
	// Grant keeps a standing grant. A group in it, other than as a
	// connector, is its lead.
	Grant(ctx context.Context, g Grant) error
	// Settings answers the settings.
	Settings(ctx context.Context) (Settings, error)
	// SetSettings changes the settings.
	SetSettings(ctx context.Context, s Settings) error
}

type service struct {
	repository   Repository
	participants Participants
	history      History
	now          func() time.Time
}

// NewService returns the Service over repository, asking participants
// and history for the facts of a check.
func NewService(repository Repository, participants Participants, history History, now func() time.Time) Service {
	return &service{repository: repository, participants: participants, history: history, now: now}
}

func (s *service) Grant(ctx context.Context, g Grant) error {
	principal, err := s.participants.Resolve(ctx, g.Principal)
	if err != nil {
		return fmt.Errorf("grant to %q: %w", g.Principal, err)
	}
	g.Principal = principal.ID
	switch g.Action {
	case ActionChatSend, ActionMailSend, ActionWake:
		recipient, err := s.participants.Resolve(ctx, g.Resource)
		if err != nil {
			return fmt.Errorf("grant on %q: %w", g.Resource, err)
		}
		g.Resource = recipient.ID
	case ActionToolCall:
	default:
		return ErrAction
	}
	return s.repository.AddGrant(ctx, g)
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
