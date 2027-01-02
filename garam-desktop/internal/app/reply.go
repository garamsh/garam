package app

import (
	"cmp"
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// ReplyNotifier tells the person of each chat a Bot sends them, a reply
// among them, once.
type ReplyNotifier struct {
	messages message.Service
	send     func(Notification) error
	sleep    place.Sleep
	speech   *Speech
}

// NewReplyNotifier returns a ReplyNotifier of messages that tells by
// send in the language speech picks and waits between reads by sleep.
func NewReplyNotifier(
	messages message.Service, send func(Notification) error, sleep place.Sleep, speech *Speech,
) *ReplyNotifier {
	return &ReplyNotifier{messages: messages, send: send, sleep: sleep, speech: speech}
}

// Run tells at once, so what no earlier run told of is told, and again
// until ctx ends. It reports each failure to failed.
func (n *ReplyNotifier) Run(ctx context.Context, failed func(error)) {
	tell := func(reply message.Message) error {
		title, body := chatWords(n.speech.Tongue(ctx), reply.Sender, reply.RepliedTo != "")
		// A message that names no chat is in the first, which has the
		// Bot's ID.
		return n.send(Notification{
			ID: reply.ID, Chat: reply.Sender, Thread: cmp.Or(reply.Chat, reply.Sender), Title: title, Body: body,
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
