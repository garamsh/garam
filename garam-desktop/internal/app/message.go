package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// MessageService is the owner's chat, mail, inbox and the sends and
// tool calls waiting for the owner.
type MessageService struct {
	messages message.Service
	opens    Opens
}

// NewMessageService returns the service over messages.
func NewMessageService(messages message.Service) *MessageService {
	return &MessageService{messages: messages}
}

// NewAccessedMessageService returns the service over messages whose
// owner's reads of another bot's mailbox and chat go through the rule
// table, which writes each to that bot's record (ADR-0258). The owner's
// sends do, through the messages given to the service. It is a function
// rather than a method so the page's bindings do not carry it.
func NewAccessedMessageService(messages message.Service, opens Opens) *MessageService {
	return &MessageService{messages: messages, opens: opens}
}

// opened is the owner's open of target of bot, which no bot but another
// is.
func (s *MessageService) opened(ctx context.Context, bot string, target botaccess.Target) error {
	if s.opens.Access == nil || bot == participant.OwnerID {
		return nil
	}
	return s.opens.open(ctx, participant.OwnerID, bot, target)
}

// SendMessage keeps the owner's chat to the bot, which the courier
// gives it as a task.
func (s *MessageService) SendMessage(ctx context.Context, bot, body string) (message.Message, error) {
	return s.send(ctx, message.Draft{Kind: message.KindChat, Recipient: bot, Body: body})
}

// SendMessageWithFiles keeps the owner's chat to the bot with the
// files attached to it. The core keeps their bytes.
func (s *MessageService) SendMessageWithFiles(
	ctx context.Context, bot, body string, files []message.Upload,
) (message.Message, error) {
	return s.send(ctx, message.Draft{
		Kind: message.KindChat, Recipient: bot, Body: body, Files: files,
	})
}

// MessageFile answers the file at index of a message of the owner's
// chat, in the order it was attached.
func (s *MessageService) MessageFile(ctx context.Context, id string, index int) (message.Upload, error) {
	return s.messages.File(ctx, id, index)
}

// SendMail keeps the owner's mail to recipient, answering the message
// repliedTo where that is one.
func (s *MessageService) SendMail(
	ctx context.Context, recipient, body, repliedTo string,
) (message.Message, error) {
	return s.send(ctx, message.Draft{
		Kind: message.KindMail, Recipient: recipient, Body: body, RepliedTo: repliedTo,
	})
}

func (s *MessageService) send(ctx context.Context, draft message.Draft) (message.Message, error) {
	draft.Sender = participant.OwnerID
	return s.messages.Send(ctx, draft)
}

// ConversationEvents answers what happened in the chat of the owner
// with the bot besides messages: the tools the bot used and the
// answers other bots sent it, in order.
func (s *MessageService) ConversationEvents(ctx context.Context, bot string) ([]message.Event, error) {
	if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
		return nil, err
	}
	return s.messages.Events(ctx, participant.OwnerID, bot)
}

// Waiting answers the messages whose tasks wait in the hub for the bot,
// oldest first.
func (s *MessageService) Waiting(ctx context.Context, bot string) ([]message.Entry, error) {
	if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
		return nil, err
	}
	return s.messages.Waiting(ctx, bot)
}

// Conversation answers the chat between the owner and the bot.
func (s *MessageService) Conversation(ctx context.Context, bot string) ([]message.Entry, error) {
	if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
		return nil, err
	}
	return s.messages.Conversation(ctx, participant.OwnerID, bot)
}

// ConversationBetween answers the chat between two participants, which
// the owner reads and does not take part in.
func (s *MessageService) ConversationBetween(ctx context.Context, a, b string) ([]message.Entry, error) {
	for _, bot := range []string{a, b} {
		if err := s.opened(ctx, bot, botaccess.TargetChat); err != nil {
			return nil, err
		}
	}
	return s.messages.Conversation(ctx, a, b)
}

// Conversations answers every chat the participant takes part in, the
// latest first.
func (s *MessageService) Conversations(ctx context.Context, participant string) ([]message.Conversation, error) {
	if err := s.opened(ctx, participant, botaccess.TargetChat); err != nil {
		return nil, err
	}
	return s.messages.Conversations(ctx, participant)
}

// Exchanged answers the mail the participant sent or received, its
// threads with each participant on the other end, in order. What it
// sent reads as read.
func (s *MessageService) Exchanged(ctx context.Context, participant string) ([]message.Mail, error) {
	if err := s.opened(ctx, participant, botaccess.TargetMailbox); err != nil {
		return nil, err
	}
	return s.messages.Exchanged(ctx, participant)
}

// MarkRead marks one of the owner's mails read.
func (s *MessageService) MarkRead(ctx context.Context, id string) error {
	return s.messages.MarkRead(ctx, participant.OwnerID, id)
}

// HeldMessages answers the messages waiting for the owner.
func (s *MessageService) HeldMessages(ctx context.Context) ([]message.Message, error) {
	return s.messages.Held(ctx)
}

// ApproveMessage sends the held message, once or granting it for good.
func (s *MessageService) ApproveMessage(ctx context.Context, id string, forGood bool) error {
	return s.messages.Approve(ctx, id, forGood)
}

// RefuseMessage refuses the held message.
func (s *MessageService) RefuseMessage(ctx context.Context, id string) error {
	return s.messages.Refuse(ctx, id)
}

// GrantRequests answers the grant requests waiting for the owner.
func (s *MessageService) GrantRequests(ctx context.Context) ([]message.Request, error) {
	return s.messages.Requests(ctx)
}

// ApproveGrantRequest grants what the request asks for.
func (s *MessageService) ApproveGrantRequest(ctx context.Context, id string) error {
	return s.messages.Grant(ctx, id)
}

// RefuseGrantRequest closes the request without a grant.
func (s *MessageService) RefuseGrantRequest(ctx context.Context, id string) error {
	return s.messages.Decline(ctx, id)
}

// deliverEvery is how often the tasks are moved on, and deliverWait how
// long one pass may take.
const (
	deliverEvery = 2 * time.Second
	deliverWait  = 30 * time.Second
)

// Courier carries the hub's tasks to the bots and their replies back.
type Courier struct {
	messages message.Service
	sleep    place.Sleep
}

// NewCourier returns the Courier of messages, which paces itself by
// sleep.
func NewCourier(messages message.Service, sleep place.Sleep) *Courier {
	return &Courier{messages: messages, sleep: sleep}
}

// Run delivers at once, so what ended while the app was closed arrives,
// and again until ctx ends.
func (c *Courier) Run(ctx context.Context, failed func(error)) {
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, deliverWait)
		_, err := c.messages.Deliver(passCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if c.sleep(ctx, deliverEvery) != nil {
			return
		}
	}
}
