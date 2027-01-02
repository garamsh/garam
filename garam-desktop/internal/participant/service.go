package participant

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

// Service is what the hub does with participants.
type Service interface {
	// EnsureOwner keeps the owner, under name, unless it is kept.
	EnsureOwner(ctx context.Context, name string) error
	// EnsureCorrespondent keeps the participant id, a person named name
	// that stands for people outside this PC in a bot's inbox, unless it
	// is kept. It is no owner and takes no part in a chat.
	EnsureCorrespondent(ctx context.Context, id, name string) error
	// CreateBot keeps a new bot and declares its Bot.
	CreateBot(ctx context.Context, bot NewBot) (Participant, error)
	// SetEngine has the bot id run on the engine harness, by its
	// catalog ID, after its current task, and answers the bot. Its
	// SOUL and its memory stay. A person is ErrNotBot.
	SetEngine(ctx context.Context, id, harness string) (Participant, error)
	// SetModel has the bot id run model, one of its engine's by its
	// catalog ID or empty for the engine's own, after its current task,
	// and answers the bot. A model its engine lacks is
	// engine.ErrUnknownModel, and a person is ErrNotBot.
	SetModel(ctx context.Context, id, model string) (Participant, error)
	// OffersModel is why the bot id may not be given model: one its engine
	// lacks is engine.ErrUnknownModel, and a person is ErrNotBot.
	OffersModel(ctx context.Context, id, model string) error
	// WorkspaceKinds says, for each kind, whether this PC can run it.
	WorkspaceKinds(ctx context.Context) ([]KindStatus, error)
	// WorkspaceDefault answers where a bot that names no kind works.
	WorkspaceDefault(ctx context.Context) (WorkspaceKind, error)
	// PreviewWorkspaceDefault says which bots would restart if the
	// default became kind, and changes nothing.
	PreviewWorkspaceDefault(ctx context.Context, kind WorkspaceKind) (DefaultChange, error)
	// SetWorkspaceDefault keeps kind as the default and has the bots
	// that follow it work there, each after its current task. A kind
	// this PC cannot run is ErrKindNotReady and changes nothing. Where
	// some bot could not be changed the default is kept, and asking
	// again repeats what failed.
	SetWorkspaceDefault(ctx context.Context, kind WorkspaceKind) (DefaultChange, error)
	// SetWorkspaceKind has the bot id work in kind after its current
	// task, and answers the bot. An empty kind has it follow the
	// default. A person is ErrNotBot.
	SetWorkspaceKind(ctx context.Context, id string, kind WorkspaceKind) (Participant, error)
	// Rename changes the display name of the bot id, which keeps its
	// identifier. No participant is ErrUnknown, and a person is
	// ErrNotBot.
	Rename(ctx context.Context, id, name string) error
	// SetLook changes how the bot id is drawn. No participant is
	// ErrUnknown, and a person is ErrNotBot.
	SetLook(ctx context.Context, id, look string) error
	// Retire stops the bot id at once and deletes its Bot, so it can no
	// longer run or act. The participant stays, with its chats and mail,
	// as the record of what it did. A person is ErrNotBot.
	Retire(ctx context.Context, id string) error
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
	turns      turns
	// keyModels are the models kept keys allow, nil for none.
	keyModels func(ctx context.Context, harness string) ([]string, error)
}

// Option changes what NewService makes.
type Option func(*service)

// WithKeyModels has a Bot be given any model f answers for its engine,
// beside those the engine's catalog holds.
func WithKeyModels(f func(ctx context.Context, harness string) ([]string, error)) Option {
	return func(s *service) { s.keyModels = f }
}

// offers says whether a Bot on runsOn may be given model.
func (s *service) offers(ctx context.Context, runsOn engine.Engine, model string) (bool, error) {
	if runsOn.HasModel(model) || s.keyModels == nil {
		return runsOn.HasModel(model), nil
	}
	allowed, err := s.keyModels(ctx, runsOn.ID)
	return slices.Contains(allowed, model), err
}

// NewService returns the Service over repository and bots.
func NewService(repository Repository, bots Bots, options ...Option) Service {
	s := &service{repository: repository, bots: bots}
	for _, option := range options {
		option(s)
	}
	return s
}

func (s *service) List(ctx context.Context) ([]Participant, error) {
	return s.repository.List(ctx)
}
