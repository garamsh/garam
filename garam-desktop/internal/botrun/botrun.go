// Package botrun tells garam of the runs of an organization's bots on
// this PC (ADR-0481 decisions 15 to 19): one begins before the bot is
// given a turn, is renewed while the bot is at it and ends with it. What
// the hub asks garam for in a turn names the turn's run. A personal bot
// has none.
package botrun

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// Ending is how a run ended, in garam's words.
type Ending string

// The endings a desktop tells.
const (
	EndedDone     Ending = "done"
	EndedFailed   Ending = "failed"
	EndedStopped  Ending = "stopped"
	EndedNotBegun Ending = "not_begun"
	// EndedNotChosen is a run of given work that the bot's owner did not
	// open the bot to.
	EndedNotChosen Ending = "not_chosen"
)

// Run is one run of a bot, for one turn of it. Turn is the message the
// bot is given, by which the hub knows a turn.
type Run struct {
	// Lane is the side Bot whose turn it is, empty for a turn of Bot
	// itself. A bot has a run of each lane at once, and none of one ends
	// another's.
	Lane string
	Turn string
	// Apart says it is of no turn: what this PC has done as the bot
	// outside one. Turn names that alone then.
	Apart        bool
	Bot          string
	Organization string
	Slug         string
	// Request names the request to begin it, and is kept before it is
	// sent: sent again, it is answered the same run.
	Request string
	// Rows are the rows of the bot's Inbox that began it, which the turn
	// is made for once garam answered. Nil for a turn that was there.
	Rows []string
	// After is the run this one goes on in place of, empty for none.
	After string
	// SplitFrom is the run of given work this one is split from, empty for
	// none. One split has no After: it is split again.
	SplitFrom string
	// Leaving says the turn was taken back: the run is to end, and the
	// turn begins another when it is given again.
	Leaving bool
	// ID is garam's of the run, empty until it was answered.
	ID string
	// ByPerson says the owner themselves sent the turn's words in the
	// chat.
	ByPerson bool
	// Outside says garam was told of outside words in it.
	Outside bool
	// Stopping says garam told this PC to stop it.
	Stopping bool
	// Renewed is when garam last answered for it, and for one of Rows
	// that was not answered yet when it was first asked.
	Renewed time.Time
}

// given says r began with what waited in the bot's Inbox.
func (r Run) given() bool { return len(r.Rows) > 0 }

// knows says a turn of r may be one of kind. One split from given work
// is of given work and of nothing else.
func (r Run) knows(kind string) bool {
	if r.SplitFrom != "" {
		return kind == KindGiven
	}
	return kind == KindOwner || r.given() && kind == KindGiven
}

// Held is garam's answer of a run.
type Held struct {
	ID string
	// Kind is what garam says started it, [KindOwner] of a turn of the
	// owner's.
	Kind string
	Stop bool
	// Rows are those of the run's rows that garam took into it. The rest
	// go on waiting.
	Rows []string
	// Askers are who the work of the rows is from, and who a bot among
	// them worked for.
	Askers []Asker
	// Outside says outside words are in what began it.
	Outside bool
	// Conversation is garam's name for the bot's conversation the work
	// belongs in, empty where it has none.
	Conversation string
}

// Asker is one of who given work is from.
type Asker struct {
	// ID is the GRN of a person or a bot, or a seat's address.
	ID   string
	Name string
	Bot  bool
}

// The kinds of a run that a desktop starts a turn for.
const (
	// KindOwner is a run for the bot's owner: of a turn of their chat, or
	// of what one asked for.
	KindOwner = "owner"
	// KindGiven is a run for what others did in the bot's organization.
	KindGiven = "given"
)

// Sentinel errors of a [Platform]. Another of its errors is garam not to
// be asked now where its kind is unavailable, unauthenticated, resource
// exhausted or aborted, and else garam's refusal. None is internal,
// which a [Repository]'s are.
var (
	// ErrUnsupported is a garam from before the runs of a desktop.
	ErrUnsupported = errorx.New(errorx.KindUnknown, "garam knows no runs of a desktop's bot")
	// ErrOver is a run that ended at garam, and one to begin in place of
	// one that lets none follow it.
	ErrOver = errorx.New(errorx.KindFailedPrecondition, "the bot's run is over at garam")
	// ErrUnknown is a run that garam has none of for this session, or a
	// bot it has none of.
	ErrUnknown = errorx.New(errorx.KindNotFound, "garam has no such run")
)

// ErrApart is what [Service.Apart] was given and did not do, as garam
// did not begin the run of it now. Its kind is unavailable, or
// unauthenticated where nobody is signed in.
var ErrApart = errors.New("garam did not let the bot begin, so nothing was done")

// LimitError is garam taking no more given work for now.
type LimitError struct {
	// After is how long garam said to wait, zero where it did not say.
	After time.Duration
	// Asker says the limit is of who asked, and not of the bot.
	Asker bool
	Err   error
}

func (e *LimitError) Error() string { return e.Err.Error() }

func (e *LimitError) Unwrap() error { return e.Err }

// Platform is garam as the runs of this PC's bots are told to it, with
// the session of the person.
type Platform interface {
	// BeginRun begins r under its Request.
	BeginRun(ctx context.Context, r Run) (Held, error)
	// RenewRun says r goes on, and outside that outside words are about
	// to come into it. It answers whether r is to stop.
	RenewRun(ctx context.Context, r Run, outside bool) (stop bool, err error)
	// EndRun says how r ended. One garam ended before is no error.
	EndRun(ctx context.Context, r Run, how Ending) error
	// ForgetRun drops the tokens this PC holds that name r.
	ForgetRun(r Run)
}

// Repository keeps the runs that garam was not told the end of, at most
// one of a turn.
type Repository interface {
	// Keep writes r in place of what was kept of its turn.
	Keep(ctx context.Context, r Run) error
	// Of answers the run of bot's turn, and false where none is kept.
	Of(ctx context.Context, bot, turn string) (Run, bool, error)
	// Open answers the runs kept, the oldest first.
	Open(ctx context.Context) ([]Run, error)
	Drop(ctx context.Context, turn string) error
	// Leave keeps that the run of bot's turn is to end.
	Leave(ctx context.Context, bot, turn string) error
}

// Registrations knows the bots that act in an organization.
// registeredbot.Service is it.
type Registrations interface {
	// Acting is registeredbot.ErrNotRegistered of a bot that acts in
	// none.
	Acting(ctx context.Context, bot string) (registeredbot.Acting, error)
	// Answer sends the organization what bot answered to its mail.
	Answer(ctx context.Context, bot string) error
}

// Turns are the turns of this PC's bots, those of their side Bots among
// them.
type Turns = message.RunTurns

// Service keeps the runs of this PC's bots as garam knows them. It is
// the message.Runs of the hub.
type Service interface {
	message.Runs
	// ReadTurns has the turns read and stopped through wrap of what they
	// were read through. It is called before the Service is used.
	ReadTurns(wrap func(Turns) Turns)
	// Leave has the run of bot's turn end, as the turn was taken back and
	// waits. It asks nothing of garam: the next Pass does.
	Leave(ctx context.Context, bot, turn string) error
	// SplitOf answers the run that what begins in bot's turn of given
	// work is split from: the one the turn's own is split from, and else
	// its own. Empty where the turn has none such.
	SplitOf(ctx context.Context, bot, turn string) (string, error)
	// In is ctx naming the run of bot's turn to what asks garam with it,
	// and ctx itself where the turn has none that stands.
	In(ctx context.Context, bot, turn string) (context.Context, error)
	// InHand is In of the turn bot has in hand of its own, where it is at
	// one at a time. It is for what asks by the bot alone, as its gateway
	// does, and answers none of a side Bot's run.
	InHand(ctx context.Context, bot string) (context.Context, error)
	// Apart has f done as bot outside a turn of it, as what its owner
	// approved is: in a run of its own, which f's ctx names and which
	// ends with f. outside says the words of it stand for outside ones. f
	// is done in none for a bot that acts in no organization and for a
	// garam that knows no runs. It is not done where garam did not begin
	// the run, which is an error of its own: [ErrApart].
	Apart(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error
	// BeginGiven begins a run of bot for rows of its Inbox and answers the
	// turn that is to be made for it. It is ended as not begun where that
	// turn is not there within a minute. Of a garam that answered nothing
	// the same is asked again by the next call, whatever its rows. outside
	// says outside words are in what the rows are of.
	BeginGiven(ctx context.Context, bot string, rows []string, outside bool) (turn string, held Held, err error)
	// EndGiven ends the run BeginGiven answered, whose turn was not made.
	EndGiven(ctx context.Context, bot, turn string, how Ending) error
	// Pass renews the runs that are due and ends those whose turn ended.
	// One that fails holds up no other.
	Pass(ctx context.Context) error
}

type inRun struct{}

// Of is the ID of the run that ctx names, empty for none.
func Of(ctx context.Context) string {
	id, _ := ctx.Value(inRun{}).(string)
	return id
}

// WithID is ctx naming the run id.
func WithID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, inRun{}, id)
}
