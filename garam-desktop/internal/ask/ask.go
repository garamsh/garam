// Package ask keeps the cards the bots of this PC ask their owner with
// (ADR-0432). A press does only what is kept in the card's row, checked
// again as it is pressed: nothing is read from what the card says.
package ask

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
)

// Ref names what a card points at where that is kept elsewhere.
type Ref string

// What a card can point at.
const (
	RefHeldMessage Ref = "held_message"
	RefHeldTask    Ref = "held_task"
	RefHeldComment Ref = "held_comment"
	RefGrant       Ref = "grant"
	RefQuestion    Ref = "cowork_question"
)

// Card is one card of a bot's chat with the owner.
type Card struct {
	card.Card
	Bot string
	// Task is the message ID of the turn that asked.
	Task    string
	RefKind Ref
	Ref     string
	// Gone is set on a card withdrawn because what it asked about no
	// longer waits, and not because the bot asked again.
	Gone bool `json:"gone"`
	// EndedAt is when a card that was withdrawn ended, absent for any
	// other.
	EndedAt *time.Time `json:"endedAt,omitempty"`
	// ContentFrom is filled for a platform's card alone.
	ContentFrom []message.ContentSource `json:"contentFrom,omitempty"`
	// Unread is set on an open card whose asked text could not be read
	// just now, so what it points at is listed where it waits too.
	Unread bool `json:"unread"`
	// Chat is the ID of the chat of the bot that the card is in.
	Chat string `json:"chat,omitempty"`
	// Device names the other device of the owner's that the card was
	// answered on, empty for this PC.
	Device string `json:"device,omitempty"`
	// Press is Away's, empty for an answer on this PC.
	Press string `json:"-"`
	// Contacts are the IDs a contact card's buttons stand for, by place.
	Contacts []string `json:"-"`
}

// Away is where an answer from another device of the owner's was given.
type Away struct {
	// Device is what that device is called, and Press names the one press
	// on it, so that one that comes again is known.
	Device, Press string
}

// Row is a Card as it is kept.
type Row struct {
	Card
	// Effect is what a press does. No screen is answered it.
	Effect []byte
	// Told is set once the bot was given the answer.
	Told bool
	// Unsent is set where the owner allowed a held send that could then
	// no longer be done.
	Unsent bool
}

// Writes is what one answer changes in the hub's database, all of it or
// nothing.
type Writes struct {
	// Card is the ID of the card answered, which is still open.
	Card   string
	Answer card.Answer
	Away
	// Grant is given for good.
	Grant *permission.Grant
	// Effect, where set, is kept in place of the card's.
	Effect []byte
	// Request is the grant request answered with RequestState.
	Request      string
	RequestState message.RequestState
	// Release and Refuse are held messages. One that is released away
	// from this PC bears message.MarkAway.
	Release, Refuse string
	// Unsent is set on the card as Row.Unsent is.
	Unsent bool
	// Message is what the owner says next, which gives Bot a task, and
	// Told the cards it tells the bot of.
	Message *message.Message
	Bot     string
	Told    []string
}

// Repository keeps the cards.
type Repository interface {
	// Add keeps r. Where withdraw is set, the bot's open cards that are
	// no held send are withdrawn with it.
	Add(ctx context.Context, r Row, withdraw bool) error
	// Get answers ErrUnknown for an ID of none.
	Get(ctx context.Context, id string) (Row, error)
	// Open answers every open card, the oldest first.
	Open(ctx context.Context) ([]Row, error)
	// Of answers bot's cards, the oldest first.
	Of(ctx context.Context, bot string) ([]Row, error)
	// Change keeps r's choices, facts, effect and revision.
	Change(ctx context.Context, r Row) error
	// Withdraw takes back the card id at at, whose target is gone.
	Withdraw(ctx context.Context, id string, at time.Time) error
	// Commit makes w, or answers false where the card is not open.
	Commit(ctx context.Context, w Writes) (bool, error)
	// Delete drops bot's cards, but for those deferred, and DeleteChat
	// those of the chat chat alone.
	Delete(ctx context.Context, bot string) error
	DeleteChat(ctx context.Context, chat string, until time.Time) error
	// Defer keeps the card id as one whose target is still to be
	// refused. Of and Open answer it no more.
	Defer(ctx context.Context, id string) error
	// Deferred answers every card kept by Defer.
	Deferred(ctx context.Context) ([]Row, error)
	// Drop drops the card id.
	Drop(ctx context.Context, id string) error
	// Purge deletes the arguments and answers of the calls that ended
	// before, and has none of them left to tell.
	Purge(ctx context.Context, before time.Time) error
	// Told records that message told the bot of the cards ids.
	Told(ctx context.Context, ids []string, message string) error
}

// The refusals of a card.
var (
	ErrUnknown = errorx.NewWithCode(errorx.KindNotFound, "card.unknown", "no such card", nil)
	// ErrOwnersChat is an ask from a turn that is not of the owner's
	// chat.
	ErrOwnersChat = errorx.New(errorx.KindPermissionDenied,
		"you can ask with a card only in a task from your owner's chat")
	// ErrAsked is a second ask of one turn.
	ErrAsked = errorx.New(errorx.KindFailedPrecondition,
		"you already asked in this task: end your turn, and their answer comes to you")
	// ErrNobody is a contact the bot does not have.
	ErrNobody = errorx.New(errorx.KindNotFound,
		"one of those is not among your contacts: look them up and give their IDs")
	// ErrNoConnector is a connector the hub does not hold.
	ErrNoConnector = errorx.New(errorx.KindNotFound, "there is no such connector: list_connectors lists them")
	// ErrGiven is a connector the bot already has.
	ErrGiven = errorx.New(errorx.KindFailedPrecondition, "you are already given that connector")
	// ErrNoSkill is a skill that cannot be added to the bot.
	ErrNoSkill = errorx.New(errorx.KindNotFound,
		"one of those is not a skill that can be added to you: look with find_skills and give its ids")
	// ErrHasSkill is a skill the bot is given already.
	ErrHasSkill = errorx.New(errorx.KindFailedPrecondition,
		"you are already given one of those skills: read it with read_skill")
	// ErrHere is an answer from another device to a card that only this
	// PC's own screen answers.
	ErrHere = errorx.New(errorx.KindPermissionDenied, "this card is answered on the PC of the bot")
	// ErrCallElsewhere is a call to ask of a turn that is not of the
	// owner's chat.
	ErrCallElsewhere = errorx.New(errorx.KindPermissionDenied,
		"your owner has to allow this call, which can be asked only in a task from their chat: it was not made")
	// ErrCallLarge is a call with more arguments than one can look
	// through.
	ErrCallLarge = errorx.New(errorx.KindInvalidArgument,
		"the arguments are over 64 KiB, more than your owner can look through: make the call smaller")
	// ErrCallsFull is a call of a bot that has as many waiting as it may.
	ErrCallsFull = errorx.New(errorx.KindResourceExhausted,
		"you have 20 calls waiting for your owner: end your turn until they answer")
	// ErrSaid is an answer with nothing to say in the chat.
	ErrSaid = errorx.New(errorx.KindInvalidArgument, "an answer says in the chat what was answered")
	// ErrCallTool is a tool's name no card shows.
	ErrCallTool = errorx.New(errorx.KindInvalidArgument, "that is no tool's name")
	// ErrCallStopped is a call of a turn a person asked to stop.
	ErrCallStopped = errorx.New(errorx.KindFailedPrecondition, "your work was stopped, so nothing is asked")
)
