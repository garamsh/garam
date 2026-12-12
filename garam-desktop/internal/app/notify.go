package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// notifyEvery is how long after one read the Bots are read again.
const notifyEvery = 5 * time.Second

// Notification is one thing to tell the person about one Bot's fault,
// one chat a bot sent them or one item handed to them.
type Notification struct {
	// ID is that of the chat or the hand-off told of, empty for a
	// fault. A notification replaces an earlier one of the same ID, or
	// of the same Bot's fault.
	ID string
	// Bot is the Bot whose fault is told of, empty for any other
	// notification.
	Bot string
	// Chat is the participant whose chat with the person holds the
	// message ID, which a click opens, empty for any other
	// notification.
	Chat string
	// Item is the item a hand-off told of, which a click opens, empty
	// for any other notification.
	Item  string
	Title string
	Body  string
}

// Notifier tells the person when a Bot stops responding or fails to
// start, once for each time it does.
type Notifier struct {
	list   func(context.Context) ([]place.Bot, error)
	send   func(Notification) error
	sleep  place.Sleep
	speech *Speech
	// seen holds each Bot's fault as read last, nil before a first read.
	seen map[string]place.Fault
}

// NewNotifier returns a Notifier that reads the Bots by list, tells by
// send in the language speech picks and waits between reads by sleep.
func NewNotifier(
	list func(context.Context) ([]place.Bot, error), send func(Notification) error, sleep place.Sleep, speech *Speech,
) *Notifier {
	return &Notifier{list: list, send: send, sleep: sleep, speech: speech}
}

// Run reads until ctx ends, and reports each failed send to failed. A
// failed read changes nothing, so a daemon that comes back does not
// tell again what it told before.
func (n *Notifier) Run(ctx context.Context, failed func(error)) {
	for ctx.Err() == nil {
		readCtx, cancel := context.WithTimeout(ctx, listWait)
		bots, err := n.list(readCtx)
		cancel()
		if err == nil {
			n.observe(ctx, bots, failed)
		}
		if n.sleep(ctx, notifyEvery) != nil {
			return
		}
	}
}

// observe tells of each fault that is new since the last read. The
// first read tells nothing: nothing changed while the app watched, and
// the dashboard shows what it holds.
func (n *Notifier) observe(ctx context.Context, bots []place.Bot, failed func(error)) {
	seen := make(map[string]place.Fault, len(bots))
	for _, bot := range bots {
		seen[bot.Name] = bot.Fault
		if n.seen == nil || bot.Fault == place.NoFault || n.seen[bot.Name] == bot.Fault {
			continue
		}
		if err := n.send(notificationOf(bot, n.speech.Tongue(ctx))); err != nil {
			failed(err)
		}
	}
	n.seen = seen
}

// notificationOf words the fault of bot, which has one, in t.
func notificationOf(bot place.Bot, t Tongue) Notification {
	if bot.Fault == place.Unresponsive {
		title, body := faultWords(t, bot.Name, bot.Available.Since)
		return Notification{Bot: bot.Name, Title: title, Body: body}
	}
	title, body := startWords(t, bot.Name)
	return Notification{Bot: bot.Name, Title: title, Body: body}
}
