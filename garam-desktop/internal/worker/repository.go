package worker

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// Repository keeps the workers. Each method is one transaction, and
// every state it keeps is what Next answers.
type Repository interface {
	// Create keeps a new worker, waiting for room, with its first turn.
	// It answers ErrNameTaken where a worker of the chat that is not
	// dismissed has the name.
	Create(ctx context.Context, w Worker, first Turn) error
	// Worker answers the worker id, or ErrUnknown.
	Worker(ctx context.Context, id string) (Worker, error)
	// BySideBot answers the worker whose side Bot is name, and false
	// for none.
	BySideBot(ctx context.Context, name string) (Worker, bool, error)
	// Workers answers the bot's workers, and every bot's for an empty
	// one, the oldest first.
	Workers(ctx context.Context, bot string) ([]Worker, error)
	// Apply keeps what e does to the worker. Where it stops or
	// dismisses, no turn of the worker's stays queued or given. One it
	// dismisses has its files kept, until SetKept says they are gone.
	Apply(ctx context.Context, id string, e Event, at time.Time) (Worker, error)
	// Mark adds marks to the worker's. None is ever taken away.
	Mark(ctx context.Context, id string, marks message.Marks) error
	// SetKept keeps the size of the files left of the worker, nil once
	// none are. It is then no longer Unread.
	SetKept(ctx context.Context, id string, bytes *int64) error
	// SawFiles keeps when files outside the repositories of the worker's
	// folder were first found. A later one changes nothing.
	SawFiles(ctx context.Context, id string, at time.Time) error
	// SetRemoving keeps whether a removal of the worker's folder was
	// asked for.
	SetRemoving(ctx context.Context, id string, removing bool) error
	// Rest keeps that the worker was held at that time.
	Rest(ctx context.Context, id string, at time.Time) error
	// ToldDismissed keeps that the chat was told the worker was
	// dismissed.
	ToldDismissed(ctx context.Context, id string) error
	// Uncopied answers the side Bots whose copies are still to be made,
	// each of a worker kept: the worker_making rows,
	// and Copied keeps that one's are made, or never will be. Create
	// keeps its worker's as owed where Worker.Uncopied says so.
	Uncopied(ctx context.Context) ([]string, error)
	Copied(ctx context.Context, sideBot string) error
	// FailTurn ends the queued turn, which was never given, as failed
	// with why, and drops the worker's other queued turns.
	FailTurn(ctx context.Context, turn string, why Why, at time.Time) (Worker, error)
	// Leaving keeps that the lead bot is being deleted, Departing
	// answers those, and Forget removes all that is kept of the bot's
	// workers, the mark among it.
	Leaving(ctx context.Context, bot string) error
	Departing(ctx context.Context) ([]string, error)
	// Stayed takes back Leaving.
	Stayed(ctx context.Context, bot string) error
	// Leads answers each bot and identity that workers were started
	// for, and ForgetOthers removes what is kept of the bot's workers
	// that were started for another identity than this one.
	Leads(ctx context.Context) ([]LeadRecord, error)
	ForgetOthers(ctx context.Context, bot, identity string) error
	Forget(ctx context.Context, bot string) error
	// KeepClone keeps c in place of the worker's clone of its name.
	KeepClone(ctx context.Context, id string, c Clone) error

	// QueueTurn keeps t as one that waits, and its words as the answer
	// to what the worker asked and was not answered.
	QueueTurn(ctx context.Context, t Turn) (Worker, error)
	// BeginTurn keeps that the queued turn is given. It answers ErrState
	// where the turn is not queued or the worker has one given.
	BeginTurn(ctx context.Context, turn string, at time.Time) (Worker, error)
	// EndTurn ends the given turn with its result, failed saying why
	// where it failed. A worker with a turn still queued waits for it.
	// It answers ErrState where the turn is not given.
	EndTurn(ctx context.Context, turn, result string, failed Why, at time.Time) (Worker, error)
	// RequeueTurn takes a given turn back, to go on later, adds what it
	// ran to its Ran and keeps what held, a held event, says holds it. It
	// answers ErrState where the turn is not given.
	RequeueTurn(ctx context.Context, turn string, held Event, at time.Time) (Worker, error)
	// Turn answers the turn id, and false for none.
	Turn(ctx context.Context, id string) (Turn, bool, error)
	// Turns answers the worker's turns, the first queued first.
	Turns(ctx context.Context, id string) ([]Turn, error)
	// TurnsIn answers every worker's turns in state, the first queued
	// first.
	TurnsIn(ctx context.Context, state TurnState) ([]Turn, error)
	// Untold answers every worker's ended turns the lead was not told
	// of, the first ended first. One that was stopped is none of them.
	Untold(ctx context.Context) ([]Turn, error)
	// Told keeps that the lead was told how the turn ended.
	Told(ctx context.Context, turn string) error

	// Ask keeps a question of the worker's given turn.
	Ask(ctx context.Context, q Question) error
	// Questions answers the worker's, the first asked first.
	Questions(ctx context.Context, id string) ([]Question, error)
}
