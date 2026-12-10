package message

import (
	"context"
	"crypto/rand"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Participants is who a message may be sent to.
type Participants interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// Service is what the hub does with messages.
type Service interface {
	// Send keeps the owner's chat to the bot, which becomes a task.
	Send(ctx context.Context, bot, body string) (Message, error)
	// Conversation answers the chat between the owner and the bot.
	Conversation(ctx context.Context, bot string) ([]Entry, error)
	// Deliver moves every bot's task one step on and answers the replies
	// it kept. A daemon that cannot be asked is no error: the tasks wait.
	// Only one call may run at a time.
	Deliver(ctx context.Context) ([]Message, error)
}

type service struct {
	repository   Repository
	participants Participants
	bots         Bots
	now          func() time.Time
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(
	repository Repository, participants Participants, bots Bots,
	now func() time.Time,
) Service {
	return &service{repository: repository, participants: participants, bots: bots, now: now}
}

func (s *service) Send(ctx context.Context, bot, body string) (Message, error) {
	if body == "" || len(body) > maxBody {
		return Message{}, ErrBody
	}
	all, err := s.participants.List(ctx)
	if err != nil {
		return Message{}, err
	}
	if !slices.ContainsFunc(all, func(p participant.Participant) bool {
		return p.ID == bot && p.Kind == participant.KindBot
	}) {
		return Message{}, ErrNotABot
	}
	m := s.message(participant.OwnerID, bot, body, "")
	return m, s.repository.Add(ctx, m, bot)
}

func (s *service) Conversation(ctx context.Context, bot string) ([]Entry, error) {
	return s.repository.Conversation(ctx, participant.OwnerID, bot)
}

// message is a new Message. Its ID is random: the daemon never frees an
// identifier, so one counted by a database that was lost would collide.
func (s *service) message(sender, recipient, body, repliedTo string) Message {
	return Message{
		ID: rand.Text(), Sender: sender, Recipient: recipient, Body: body,
		RepliedTo: repliedTo, SentAt: s.now().UTC(),
	}
}
