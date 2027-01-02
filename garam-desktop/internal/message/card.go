package message

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// OpenCardNote is put before the owner's message to a bot while a card
// the bot asked is still open (ADR-0432).
const OpenCardNote = "The card you asked them with is still open: they wrote this without answering it."

// ErrNotTheirChat is a turn that is not of the owner's chat with the
// bot.
var ErrNotTheirChat = errors.New("that message is not of the owner's chat with the bot")

// WithOpenCards has a bot told that a card it asked is still open.
func WithOpenCards(open func(ctx context.Context, bot string) (bool, error)) Option {
	return func(s *service) { s.openCard = open }
}

// Untold is what garam has yet to tell a bot of the cards it asked with.
type Untold struct {
	// Note goes before the message, and is empty where there is nothing.
	Note  string
	Marks Marks
	// Told records that the message id told it.
	Told func(ctx context.Context, id string) error
}

// WithUntold has the owner's message to a bot carry what untold answers,
// which is given the message's words.
func WithUntold(untold func(ctx context.Context, bot, body string) (Untold, error)) Option {
	return func(s *service) { s.untold = untold }
}

// StopAsked implements Service.
func (s *service) StopAsked(ctx context.Context, id string) (bool, error) {
	task, err := s.repository.Task(ctx, id)
	if errors.Is(err, ErrUnknown) {
		return false, nil
	}
	return task.StopAsked, err
}

// WithStopped has told called with the ID of each turn whose work was
// stopped.
func WithStopped(told func(ctx context.Context, id string) error) Option {
	return func(s *service) { s.stopped = told }
}

// WithOver has told called with the ID of each turn once it is recorded
// as ended or as asked to stop, before the bot is given another.
func WithOver(told func(id string)) Option {
	return func(s *service) { s.over = told }
}

func (s *service) tellOver(id string) {
	if s.over != nil {
		s.over(id)
	}
}

// askStop records that the turn id is asked to stop.
func (s *service) askStop(ctx context.Context, id string) error {
	if err := s.repository.AskStop(ctx, id, true); err != nil {
		return err
	}
	s.tellOver(id)
	return nil
}

// ended records that the task id ended now.
func (s *service) ended(ctx context.Context, id string) error {
	if err := s.repository.Ended(ctx, id, s.now()); err != nil {
		return err
	}
	s.tellOver(id)
	return nil
}

// Deciding implements Service.
func (s *service) Deciding(f func() error) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	return f()
}

// Turn implements Service.
func (s *service) Turn(ctx context.Context, id string) (Message, error) {
	m, err := s.repository.Message(ctx, id)
	if err != nil {
		return Message{}, err
	}
	// What follows from a turn is held as that turn was.
	task, err := s.repository.Task(ctx, id)
	if errors.Is(err, ErrUnknown) {
		return m, nil
	}
	said := Bearing{m.Marks, m.Writers}.And(Bearing{task.Marks, task.Writers})
	m.Marks, m.Writers = said.Marks, said.Writers
	return m, err
}

// Following implements Service. What the turn asked was bound to, the
// next is: Own and Automation are copied from it.
func (s *service) Following(asked Message, body, card, note string, pressed bool) (Message, error) {
	if !OfOwnersChat(asked, asked.Recipient) {
		return Message{}, ErrNotTheirChat
	}
	if !s.Fits(body) {
		return Message{}, ErrBody
	}
	m := s.message(KindChat, participant.OwnerID, asked.Recipient, body, "")
	m.Own, m.Automation, m.ForOrganization = asked.Own, asked.Automation, asked.ForOrganization
	m.Card, m.CardNote, m.Pressed = card, note, pressed
	m.Chat = asked.Chat
	// A card's press lifts nothing (ADR-0450 decision 15).
	m.Marks, m.Wake, m.Beginner, m.OfGiven = asked.Marks, asked.Wake, asked.Beginner, asked.OfGiven
	if asked.given() != nil {
		// The run of given work has ended. The owner begins this one.
		m.Own, m.Wake, m.Beginner, m.OfGiven = true, false, Beginner{}, true
	}
	return m, nil
}

// OfOwnersChat says whether m is the owner's chat to bot, an
// automation's firing included, and no request from outside.
func OfOwnersChat(m Message, bot string) bool {
	return m.Kind == KindChat && m.Sender == participant.OwnerID && m.Recipient == bot && m.Outside == ""
}
