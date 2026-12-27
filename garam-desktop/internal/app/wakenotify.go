package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// LimitedWakes tells once of each bot whose wakes are newly held back.
type LimitedWakes interface {
	TellLimited(ctx context.Context, tell func(message.Limited) error) error
}

// Named answers the participant an identifier is of.
type Named interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}

// WakeNotifier tells the person that the wakes of a bot of theirs are
// held back, once for each time they are (ADR-0450 decision 20).
type WakeNotifier struct {
	wakes  LimitedWakes
	names  Named
	send   func(Notification) error
	sleep  place.Sleep
	speech *Speech
}

// NewWakeNotifier returns a WakeNotifier over wakes that tells by send
// in the language speech picks and waits between reads by sleep.
func NewWakeNotifier(
	wakes LimitedWakes, names Named, send func(Notification) error, sleep place.Sleep, speech *Speech,
) *WakeNotifier {
	return &WakeNotifier{wakes: wakes, names: names, send: send, sleep: sleep, speech: speech}
}

// Run tells at once and again until ctx ends, and reports each failure
// to failed.
func (n *WakeNotifier) Run(ctx context.Context, failed func(error)) {
	tell := func(l message.Limited) error {
		// The person knows the bot by the name they gave it.
		name := l.Bot
		if p, err := n.names.Resolve(ctx, l.Bot); err == nil && p.Name != "" {
			name = p.Name
		}
		words := limitedWords
		if l.Kind == message.LimitFailing {
			words = failingWords
		}
		title, body := words(n.speech.Tongue(ctx), name)
		return n.send(Notification{Bot: l.Bot, Title: title, Body: body})
	}
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, deliverWait)
		err := n.wakes.TellLimited(passCtx, tell)
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if n.sleep(ctx, deliverEvery) != nil {
			return
		}
	}
}
