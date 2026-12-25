package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// beside is the MessageSource of a bot whose messages come from a primary source and a second one polled
// beside it: a Bot of a controller binding, whose mailbox is the primary and whose chat the second
// (ADR 0105). Next asks both at once and answers the first message either gives; the other's call is
// ended, and a message it answered all the same is kept and answered by the next Next, so neither
// source is ever asked twice at once. Resume asks both for one message alone. A failure of the primary is the
// call's, as it is where the primary is alone; a failure of the second is logged and its call made again after a back-off, so a chat that
// cannot be reached never holds up the mailbox.
type beside struct {
	primary, second MessageSource
	sleep           func(ctx context.Context, d time.Duration) error
	logger          *slog.Logger

	mu sync.Mutex
	// kept holds a message a source answered after the other's was taken, or in place of the one to resume, by
	// the source's index.
	kept [2]resumer
	// from is the source of each message handed out and not yet done, by its identifier.
	from map[string]MessageSource
}

// NewBeside returns the source polling primary and second together, waiting out the second's back-off
// with wait, time's own where nil.
func NewBeside(primary, second MessageSource, wait func(context.Context, time.Duration) error, logger *slog.Logger) MessageSource {
	if wait == nil {
		wait = sleep
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &beside{primary: primary, second: second, sleep: wait, logger: logger, from: map[string]MessageSource{}}
}

// sourceAnswer is one source's answer to a call.
type sourceAnswer struct {
	index int
	m     Message
	err   error
}

func (b *beside) Next(ctx context.Context) (Message, error) {
	sources := [2]MessageSource{b.primary, b.second}
	for i, source := range sources {
		b.mu.Lock()
		kept := b.kept[i].take()
		b.mu.Unlock()
		// One kept since before its conversation was deleted is dropped.
		if checked, ok := source.(interface {
			fresh(context.Context, Message) bool
		}); kept == nil || ok && !checked.fresh(ctx, *kept) {
			continue
		}
		b.mu.Lock()
		b.from[kept.ID] = source
		b.mu.Unlock()
		return *kept, nil
	}
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	answers := make(chan sourceAnswer, len(sources))
	go func() {
		m, err := b.primary.Next(call)
		answers <- sourceAnswer{index: 0, m: m, err: err}
	}()
	go func() {
		m, err := b.retrying(call, b.second)
		answers <- sourceAnswer{index: 1, m: m, err: err}
	}()
	var taken *sourceAnswer
	var failed error
	for range sources {
		a := <-answers
		switch {
		case a.err == nil && taken == nil:
			taken = &a
			cancel()
		case a.err == nil:
			b.mu.Lock()
			b.kept[a.index] = resumer{kept: &a.m, at: time.Now()}
			b.mu.Unlock()
		case taken == nil && failed == nil && call.Err() == nil:
			// Only the primary answers an error while the call stands: the second retries its own.
			failed = a.err
			cancel()
		}
	}
	if taken == nil {
		if failed == nil {
			failed = ctx.Err()
		}
		return Message{}, failed
	}
	b.mu.Lock()
	b.from[taken.m.ID] = sources[taken.index]
	b.mu.Unlock()
	return taken.m, nil
}

// Resume answers the message id alone, from whichever source gives it, and keeps what else they answer.
func (b *beside) Resume(ctx context.Context, id string) (Message, error) {
	sources := [2]MessageSource{b.primary, b.second}
	asks := [2]func(context.Context) (Message, error){b.primary.Next, func(ctx context.Context) (Message, error) { return b.retrying(ctx, b.second) }}
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	answers := make(chan sourceAnswer, len(sources))
	for i := range sources {
		go func() {
			// No other call uses it meanwhile: a source is asked by one caller at a time.
			m, err := b.kept[i].next(call, asks[i], id)
			answers <- sourceAnswer{index: i, m: m, err: err}
		}()
	}
	first := <-answers
	cancel()
	if second := <-answers; first.err != nil && second.err == nil {
		first = second
	}
	if first.err != nil {
		return Message{}, first.err
	}
	b.mu.Lock()
	b.from[first.m.ID] = sources[first.index]
	b.mu.Unlock()

	return first.m, nil
}

// retrying asks source for a message until it answers one or ctx ends, after a back-off from 1 second
// doubling to 60, or the time it asks to be polled again at most 60 seconds, while it fails.
func (b *beside) retrying(ctx context.Context, source MessageSource) (Message, error) {
	var wait backoff
	for {
		m, err := source.Next(ctx)
		if err == nil || ctx.Err() != nil {
			return m, err
		}
		pause := wait.next(err)
		var later *RetryLater
		if errors.As(err, &later) && later.After > 0 {
			pause = min(later.After, lastWait)
		} else {
			b.logger.Warn("chat failed; polling again", "error", err, "after", pause)
		}
		if err := b.sleep(ctx, pause); err != nil {
			return Message{}, err
		}
	}
}

// Forgets passes forget to the second source, where it has conversations to forget.
func (b *beside) Forgets(forget func(ctx context.Context, conversation string) error) {
	if source, ok := b.second.(forgets); ok {
		source.Forgets(forget)
	}
}

// forgets is a source that has the Bot's workspace forget what was deleted.
type forgets interface {
	Forgets(forget func(ctx context.Context, conversation string) error)
}

// owner answers the source m came from.
func (b *beside) owner(m Message) (MessageSource, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	source, ok := b.from[m.ID]
	if !ok {
		return nil, fmt.Errorf("the message %s was not handed out", m.ID)
	}
	return source, nil
}

// Answer gives m's answer to its source, where that source takes one.
func (b *beside) Answer(ctx context.Context, m Message, outcome agent.Outcome, said string) error {
	source, err := b.owner(m)
	if err != nil {
		return err
	}
	if answerer, ok := source.(Answerer); ok {
		return answerer.Answer(ctx, m, outcome, said)
	}
	return nil
}

// suggested hands text to m's source, where that source posts one with its answer.
func (b *beside) suggested(m Message, text string) bool {
	source, err := b.owner(m)
	if err != nil {
		return false
	}
	taker, ok := source.(suggestionTaker)
	return ok && taker.suggested(m, text)
}

func (b *beside) Done(ctx context.Context, m Message, outcome agent.Outcome) error {
	source, err := b.owner(m)
	if err != nil {
		return err
	}
	b.mu.Lock()
	delete(b.from, m.ID)
	b.mu.Unlock()
	return source.Done(ctx, m, outcome)
}
