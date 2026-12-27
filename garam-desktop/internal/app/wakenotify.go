package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// LimitedWakes tells once of each bot a limit newly holds back wakes
// of.
type LimitedWakes interface {
	TellLimited(ctx context.Context, tell func(bot string) error) error
}

// WakeNotifier tells the person that a limit holds back the wakes of a
// bot of theirs, once for each time it does (ADR-0450 decision 20).
type WakeNotifier struct {
	wakes  LimitedWakes
	send   func(Notification) error
	sleep  place.Sleep
	speech *Speech
}

// NewWakeNotifier returns a WakeNotifier over wakes that tells by send
// in the language speech picks and waits between reads by sleep.
func NewWakeNotifier(
	wakes LimitedWakes, send func(Notification) error, sleep place.Sleep, speech *Speech,
) *WakeNotifier {
	return &WakeNotifier{wakes: wakes, send: send, sleep: sleep, speech: speech}
}

// Run tells at once and again until ctx ends, and reports each failure
// to failed.
func (n *WakeNotifier) Run(ctx context.Context, failed func(error)) {
	tell := func(bot string) error {
		title, body := limitedWords(n.speech.Tongue(ctx), bot)
		return n.send(Notification{Bot: bot, Title: title, Body: body})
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
