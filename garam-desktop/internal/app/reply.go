package app

import (
	"context"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// Titles answers the title of the item id.
type Titles func(ctx context.Context, id string) (string, error)

// ReplyNotifier tells the person of each chat a Bot sends them, a reply
// among them, and of each item handed to them, once.
type ReplyNotifier struct {
	messages message.Service
	titles   Titles
	send     func(Notification) error
	sleep    place.Sleep
	speech   *Speech
}

// NewReplyNotifier returns a ReplyNotifier of messages that names a
// handed item by titles, tells by send in the language speech picks and
// waits between reads by sleep.
func NewReplyNotifier(
	messages message.Service, titles Titles, send func(Notification) error, sleep place.Sleep, speech *Speech,
) *ReplyNotifier {
	return &ReplyNotifier{messages: messages, titles: titles, send: send, sleep: sleep, speech: speech}
}

// Run tells at once, so what no earlier run told of is told, and again
// until ctx ends. It reports each failure to failed.
func (n *ReplyNotifier) Run(ctx context.Context, failed func(error)) {
	tell := func(reply message.Message) error {
		if reply.Item != "" {
			return n.send(n.handOff(ctx, reply, failed))
		}
		title, body := chatWords(n.speech.Tongue(ctx), reply.Sender, reply.RepliedTo != "")
		return n.send(Notification{ID: reply.ID, Chat: reply.Sender, Title: title, Body: body})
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

// handOff is the notification of the hand-off m. An item whose title
// cannot be read is told of without it, and the failure reported.
func (n *ReplyNotifier) handOff(ctx context.Context, m message.Message, failed func(error)) Notification {
	title, err := n.titles(ctx, m.Item)
	if err != nil {
		failed(errorx.Wrap(err, fmt.Sprintf("read the title of the item %s", m.Item)))
		title = ""
	}
	words, body := handOffWords(n.speech.Tongue(ctx), m.Sender, title)
	return Notification{ID: m.ID, Item: m.Item, Title: words, Body: body}
}
