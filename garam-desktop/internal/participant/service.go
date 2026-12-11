package participant

import "context"

// Service is what the hub does with participants.
type Service interface {
	// EnsureOwner keeps the owner, under name, unless it is kept.
	EnsureOwner(ctx context.Context, name string) error
	// CreateBot keeps a new bot and declares its Bot.
	CreateBot(ctx context.Context, bot NewBot) (Participant, error)
	// Repair declares the Bots that interrupted creations left out.
	Repair(ctx context.Context) error
	// List answers every participant, ordered by ID.
	List(ctx context.Context) ([]Participant, error)
	// CreateGroup keeps a new group.
	CreateGroup(ctx context.Context, group NewGroup) (Group, error)
	// Groups answers every group with its members, ordered by ID.
	Groups(ctx context.Context) ([]Group, error)
	// Resolve answers the participant id names, which is a group's
	// lead. An id of neither is ErrUnknown.
	Resolve(ctx context.Context, id string) (Participant, error)
	// Leads reports whether lead leads a group member is in.
	Leads(ctx context.Context, lead, member string) (bool, error)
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
