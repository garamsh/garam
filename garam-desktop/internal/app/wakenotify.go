package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// LimitedWakes tells once of each bot whose wakes are newly held back,
// and of each message of another person's, which woke nobody.
type LimitedWakes interface {
	TellLimited(ctx context.Context, tell func(message.Limited) error) error
	TellUnwoken(ctx context.Context, tell func(message.Unwoken) error) error
}

// Named answers the participant an identifier is of.
type Named interface {
	Resolve(ctx context.Context, id string) (participant.Participant, error)
}

// WakeNotifier tells the person that the wakes of a bot of theirs are
// held back, once for each time they are (ADR-0450 decision 20), and of
// another person's message to one (decision 27).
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
	// The person knows a bot and a person by the names they see.
	named := func(id string) string {
		if p, err := n.names.Resolve(ctx, id); err == nil && p.Name != "" {
			return message.OneLine(p.Name)
		}
		return id
	}
	tell := func(l message.Limited) error {
		words := limitedWords
		switch l.Kind {
		case message.LimitFailing:
			words = failingWords
		case message.LimitWorkers:
			words = workersWords
		}
		title, body := words(n.speech.Tongue(ctx), named(l.Bot))
		return n.send(Notification{Bot: l.Bot, Title: title, Body: body})
	}
	unwoken := func(u message.Unwoken) error {
		title, body := unwokenWords(n.speech.Tongue(ctx), named(u.Bot), named(u.Sender))
		return n.send(Notification{Bot: u.Bot, Title: title, Body: body})
	}
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, deliverWait)
		err := errors.Join(n.wakes.TellLimited(passCtx, tell), n.wakes.TellUnwoken(passCtx, unwoken))
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if n.sleep(ctx, deliverEvery) != nil {
			return
		}
	}
}
