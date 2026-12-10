package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// ParticipantService is the hub's participants.
type ParticipantService struct {
	participants participant.Service
}

// NewParticipantService returns the service over participants.
func NewParticipantService(participants participant.Service) *ParticipantService {
	return &ParticipantService{participants: participants}
}

// Participants lists the owner and the bots.
func (s *ParticipantService) Participants(ctx context.Context) ([]participant.Participant, error) {
	return s.participants.List(ctx)
}

// CreateBot creates a bot and answers it, with the identifier it got.
func (s *ParticipantService) CreateBot(ctx context.Context, bot participant.NewBot) (participant.Participant, error) {
	return s.participants.CreateBot(ctx, bot)
}
