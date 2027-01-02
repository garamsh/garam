package message

import (
	"cmp"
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

// WithOpenCards has a bot told that a card it asked in the chat of the
// turn is still open.
func WithOpenCards(open func(ctx context.Context, bot, chat string) (bool, error)) Option {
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
// which is given the chat the message is for and the message's words.
func WithUntold(untold func(ctx context.Context, bot, chat, body string) (Untold, error)) Option {
	return func(s *service) { s.untold = untold }
}

// chatOf answers the chat of bot's that d goes into: the one it names,
// or else that of the message it answers, or else the first chat.
func (s *service) chatOf(ctx context.Context, d Draft, bot string) (string, error) {
	if d.Chat != "" || d.RepliedTo == "" {
		return cmp.Or(d.Chat, bot), nil
	}
	// The bot's own words are of a chat as the owner's are.
	answered, err := s.repository.Message(ctx, d.RepliedTo)
	if errors.Is(err, ErrUnknown) || err == nil && answered.Sender != bot && answered.Recipient != bot {
		return bot, nil
	}
	return cmp.Or(answered.Chat, bot), err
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
	m.Marks |= task.Marks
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
	m.Marks, m.Wake, m.Beginner = asked.Marks, asked.Wake, asked.Beginner
	if asked.given() != nil {
		// The run of given work has ended. The owner begins this one.
		m.Own, m.Wake, m.Beginner = true, false, Beginner{}
	}
	return m, nil
}

// OfOwnersChat says whether m is the owner's chat to bot, an
// automation's firing included, and no request from outside.
func OfOwnersChat(m Message, bot string) bool {
	return m.Kind == KindChat && m.Sender == participant.OwnerID && m.Recipient == bot && m.Outside == ""
}
