package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// ReplyNotifier tells the person of each reply a Bot makes to them,
// once.
type ReplyNotifier struct {
	messages message.Service
	send     func(Notification) error
	sleep    place.Sleep
}

// NewReplyNotifier returns a ReplyNotifier of messages that tells by
// send and waits between reads by sleep.
func NewReplyNotifier(messages message.Service, send func(Notification) error, sleep place.Sleep) *ReplyNotifier {
	return &ReplyNotifier{messages: messages, send: send, sleep: sleep}
}

// Run tells at once, so what no earlier run told of is told, and again
// until ctx ends. It reports each failure to failed.
func (n *ReplyNotifier) Run(ctx context.Context, failed func(error)) {
	tell := func(reply message.Message) error {
		return n.send(Notification{
			ID: reply.ID, Bot: reply.Sender,
			Title: reply.Sender + " replied", Body: "Open garam to read it.",
		})
	}
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, deliverWait)
		err := n.messages.Notify(passCtx, tell)
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if n.sleep(ctx, deliverEvery) != nil {
			return
		}
	}
}
