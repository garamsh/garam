package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// MessageService is the owner's chat with the bots.
type MessageService struct {
	messages message.Service
}

// NewMessageService returns the service over messages.
func NewMessageService(messages message.Service) *MessageService {
	return &MessageService{messages: messages}
}

// SendMessage keeps the owner's message to the bot, which the courier
// gives it as a task.
func (s *MessageService) SendMessage(ctx context.Context, bot, body string) (message.Message, error) {
	return s.messages.Send(ctx, bot, body)
}

// Conversation answers the chat between the owner and the bot.
func (s *MessageService) Conversation(ctx context.Context, bot string) ([]message.Entry, error) {
	return s.messages.Conversation(ctx, bot)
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
