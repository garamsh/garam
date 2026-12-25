package app

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// ParticipantService is the hub's participants.
type ParticipantService struct {
	participants participant.Service
	// personal keeps garam's record of the personal bots as they are
	// made; nil keeps none.
	personal personalRecord
	// seats is nil where no bot fills a seat.
	seats SeatBots
}

// NewParticipantService returns the service over participants. A bot it
// makes is declared to garam as the person's own through personal,
// which is nil where this PC has no account. seats is nil where no bot
// fills a seat.
func NewParticipantService(participants participant.Service, personal personalRecord, seats SeatBots) *ParticipantService {
	return &ParticipantService{participants: participants, personal: personal, seats: seats}
}

// Participants lists the owner and the bots.
func (s *ParticipantService) Participants(ctx context.Context) ([]participant.Participant, error) {
	return s.participants.List(ctx)
}

// Groups lists the groups with their leads and members, ordered by
// identifier.
func (s *ParticipantService) Groups(ctx context.Context) ([]participant.Group, error) {
	return s.participants.Groups(ctx)
}

// CreateGroup creates a group and answers it, with the identifier it
// got.
func (s *ParticipantService) CreateGroup(ctx context.Context, group participant.NewGroup) (participant.Group, error) {
	return s.participants.CreateGroup(ctx, group)
}

// CreateBot creates a bot and answers it, with the identifier it got.
func (s *ParticipantService) CreateBot(ctx context.Context, bot participant.NewBot) (participant.Participant, error) {
	made, err := s.participants.CreateBot(ctx, bot)
	if err == nil && s.personal != nil {
		s.personal.made(context.WithoutCancel(ctx), made.ID)
	}
	return made, err
}

// SetEngine has the bot run on engine, a catalog ID, after its current
// task, and answers the bot. Its SOUL and its memory stay.
func (s *ParticipantService) SetEngine(ctx context.Context, bot, engine string) (participant.Participant, error) {
	if s.seats != nil && !slices.Contains(seatEngines, engine) {
		seated, err := s.seats.Seated(ctx, bot)
		if err != nil {
			return participant.Participant{}, err
		}
		if seated {
			return participant.Participant{}, registeredbot.ErrSeatEngine
		}
	}
	return s.participants.SetEngine(ctx, bot, engine)
}

// SetModel has the bot run model, one of its engine's by its catalog ID
// or empty for the engine's own, after its current task, and answers
// the bot.
func (s *ParticipantService) SetModel(ctx context.Context, bot, model string) (participant.Participant, error) {
	return s.participants.SetModel(ctx, bot, model)
}

// SetLook changes how the bot id is drawn, here and for whoever reads
// what it wrote.
func (s *ParticipantService) SetLook(ctx context.Context, id, look string) error {
	if err := s.participants.SetLook(ctx, id, look); err != nil {
		return err
	}
	if s.personal != nil {
		s.personal.redrawn(context.WithoutCancel(ctx), id)
	}
	return nil
}

// WorkspaceKinds says, for each kind of workspace, whether this PC can
// run it.
func (s *ParticipantService) WorkspaceKinds(ctx context.Context) ([]participant.KindStatus, error) {
	return s.participants.WorkspaceKinds(ctx)
}

// WorkspaceDefault answers where a bot that names no kind works.
func (s *ParticipantService) WorkspaceDefault(ctx context.Context) (participant.WorkspaceKind, error) {
	return s.participants.WorkspaceDefault(ctx)
}

// PreviewWorkspaceDefault says which bots would restart if the default
// became kind, and changes nothing.
func (s *ParticipantService) PreviewWorkspaceDefault(
	ctx context.Context, kind participant.WorkspaceKind,
) (participant.DefaultChange, error) {
	return s.participants.PreviewWorkspaceDefault(ctx, kind)
}

// SetWorkspaceDefault keeps kind as the default and has the bots that
// follow it work there, each after its current task.
func (s *ParticipantService) SetWorkspaceDefault(
	ctx context.Context, kind participant.WorkspaceKind,
) (participant.DefaultChange, error) {
	return s.participants.SetWorkspaceDefault(ctx, kind)
}

// SetWorkspaceKind has the bot work in kind after its current task,
// and answers the bot. An empty kind has it follow the default.
func (s *ParticipantService) SetWorkspaceKind(
	ctx context.Context, bot string, kind participant.WorkspaceKind,
) (participant.Participant, error) {
	return s.participants.SetWorkspaceKind(ctx, bot, kind)
}
