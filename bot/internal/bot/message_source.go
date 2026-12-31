package bot

import (
	"context"
	"fmt"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// Message is one message the bot is given: its identifier, stable across the source's deliveries of it,
// which is its task's identifier (interface 2's TASK-1), so a message delivered twice runs once; and what
// it gives its task, nil where no task can be made of it. Trace is the W3C traceparent of the request
// garam stored it under, empty where garam carried none; its task's span continues that trace
// (garam#2961).
type Message struct {
	ID      string
	Content Content
	Trace   string
	// renewed is set by the driver where the message's task began its conversation anew (interface 2's
	// CONV-2).
	renewed bool
	// run is the name garam gave the run the message starts (garam ADR-0481 decision 18), empty where it
	// gave none.
	run string
	// stopped is set by the driver where the place stopped the message, whose end needs no line said
	// for the Bot.
	stopped bool
	// suggest is set by a source whose message asks for what the person might say next (interface 2's
	// SUGG-1).
	suggest bool
}

// Content is what a message gives its task: the owner's Instruction, or a Chat turn. It is sealed to the
// package, so a task's input is built of nothing else, and no message another bot wrote starts one
// (ADR 0148).
type Content interface {
	input() []agent.Input
}

// Instruction is a task the owner gave the bot through its inbox, which only the bot's owner writes:
// the desktop's daemon, from the owner's chat, or garam-bot send.
type Instruction string

func (i Instruction) input() []agent.Input {
	return []agent.Input{{Text: string(i)}}
}

// MessageSource is where the bot's messages come from: the chat of its controller binding, or the inbox
// directory. The driver asks for one message at a time: it calls Next again
// only after Done of the message Next last answered, and never two calls at once.
type MessageSource interface {
	// Next waits for the next message, until ctx ends. A source that asks to be polled no sooner than a
	// time answers a *RetryLater.
	Next(ctx context.Context) (Message, error)
	// Done acknowledges m, its task ended with outcome, or OutcomeRejected where no task could be made
	// of it.
	Done(ctx context.Context, m Message, outcome agent.Outcome) error
}

// OutcomeRejected is the end of a message no task could be made of: the adapter refused its task, or
// the message is no task's. It is the bot's own, and no adapter answers it.
const OutcomeRejected agent.Outcome = "rejected"

// RetryLater is a source's answer that it is to be polled again no sooner than After, as a 429 with
// Retry-After asks.
type RetryLater struct {
	After time.Duration
}

func (r *RetryLater) Error() string {
	return fmt.Sprintf("the message source asks to be polled again in %s", r.After)
}

// noMessages is the source of a bot given none: Next waits until ctx ends.
type noMessages struct{}

func (noMessages) Next(ctx context.Context) (Message, error) {
	<-ctx.Done()
	return Message{}, ctx.Err()
}

func (noMessages) Done(context.Context, Message, agent.Outcome) error { return nil }
