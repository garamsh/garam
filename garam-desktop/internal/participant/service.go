package participant

import "context"

// Service is what the hub does with participants.
type Service interface {
	// EnsureOwner keeps the owner, under name, unless it is kept.
	EnsureOwner(ctx context.Context, name string) error
	// CreateBot keeps a new bot and declares its Bot.
	CreateBot(ctx context.Context, bot NewBot) (Participant, error)
	// List answers every participant, ordered by ID.
	List(ctx context.Context) ([]Participant, error)
}

type service struct {
	repository Repository
	bots       Bots
}

// NewService returns the Service over repository and bots.
func NewService(repository Repository, bots Bots) Service {
	return &service{repository: repository, bots: bots}
}

func (s *service) List(ctx context.Context) ([]Participant, error) {
	return s.repository.List(ctx)
}
