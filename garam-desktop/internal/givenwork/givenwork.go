// Package givenwork starts a registered bot of this PC on what waits in
// its Inbox at its organization, a task given to it, work that came back,
// a comment that calls it, an answered call, as its owner lets it
// (ADR-0481 decision 11). What its owner does in a task starts it
// whatever they set.
package givenwork

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// Of is what a row of a bot's Inbox is of.
type Of string

// What a row that may start a bot is of.
const (
	OfMove    Of = "move"
	OfComment Of = "comment"
	OfCall    Of = "call"
)

// moveAnswer is the move of an answer to a question of a task.
const moveAnswer = "answer"

// startingMoves are the moves of a task that start the bot they reach.
var startingMoves = []string{"assign", "reopen", "return", "finish", moveAnswer}

// Row is one thing that happened, as garam lists it in a bot's Inbox.
type Row struct {
	ID string
	// Link is the link of what it is about, without the place in it.
	Link string
	Of   Of
	// Move is which move, of a row of one.
	Move string
	// Mentioned says the comment it is of mentions the bot.
	Mentioned bool
	// Call is garam's ID of the call, of a row of one.
	Call string
	// Outside says outside words are in it.
	Outside bool
	// From is the GRN of who did it, empty where garam names none, and
	// FromBot says that is a bot.
	From    string
	FromBot bool
	At      time.Time
}

const (
	inTask = "/iam/task/"
	inPage = "/iam/document/"
)

// link is a link a bot can be told of: one with no space or control
// character in it.
var link = regexp.MustCompile(`^grn:[A-Za-z0-9._~:/-]{1,300}$`)

// callID is an ID of a call a bot can be told of.
var callID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// starts says whether a bot may be started on r. Outside words start
// nothing: a person confirms the task that holds them first. What was
// answered of the bot's own calls or questions goes on with what it was
// at, and garam refuses an answer in a task that itself holds them.
func (r Row) starts() bool {
	switch {
	case !link.MatchString(r.Link):
		return false
	case r.Of == OfCall:
		return callID.MatchString(r.Call)
	case r.Outside && !r.answers():
		return false
	case r.Of == OfMove:
		return strings.Contains(r.Link, inTask) && slices.Contains(startingMoves, r.Move)
	case r.Of == OfComment:
		// garam knows whether the bot has the task, and refuses the row
		// where it has not and the comment does not mention it.
		return strings.Contains(r.Link, inTask) || strings.Contains(r.Link, inPage) && r.Mentioned
	}
	return false
}

// answers says whether r is of an answer to a question of a task.
func (r Row) answers() bool { return r.Of == OfMove && r.Move == moveAnswer }

// rowsAtOnce is the most rows garam takes for one run.
const rowsAtOnce = 100

// thing is the rows of one piece of work, oldest first: of one task or
// page, or the answered calls that one turn asked for.
type thing struct {
	key  string
	rows []Row
}

// things are the pieces of work among rows that may start a bot, the one
// that waited longest first. turns are the turns that asked for the calls
// among them, by call.
func things(rows []Row, turns map[string]string) []thing {
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b Row) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID)) })
	var all []thing
	for _, r := range rows {
		if !r.starts() {
			continue
		}
		key := r.Link
		if r.Of == OfCall {
			// garam takes every waiting row of the one run that asked, and
			// no other row with them.
			key = "calls of " + turns[r.Call]
			if turns[r.Call] == "" {
				// It mostly makes the rows of a run's calls at once, when
				// the last was answered.
				key = "calls at " + r.At.UTC().Format(time.RFC3339Nano)
			}
		}
		i := slices.IndexFunc(all, func(t thing) bool { return t.key == key })
		if i < 0 {
			all, i = append(all, thing{key: key}), len(all)
		}
		if len(all[i].rows) < rowsAtOnce {
			all[i].rows = append(all[i].rows, r)
		}
	}
	return all
}

func (t thing) ids() []string {
	ids := make([]string, 0, len(t.rows))
	for _, r := range t.rows {
		ids = append(ids, r.ID)
	}
	return ids
}

// outside says whether outside words are in the questions or answers of
// it, which the run that goes on with them bears from its start. garam
// keeps that of a call itself.
func (t thing) outside() bool {
	return slices.ContainsFunc(t.rows, func(r Row) bool { return r.Outside && r.answers() })
}

// calls says whether it is answered calls.
func (t thing) calls() bool { return t.rows[0].Of == OfCall }

// only is t with the rows named in ids alone.
func (t thing) only(ids []string) thing {
	t.rows = slices.DeleteFunc(slices.Clone(t.rows), func(r Row) bool { return !slices.Contains(ids, r.ID) })
	return t
}

// without is t without the rows named in ids.
func (t thing) without(ids []string) thing {
	t.rows = slices.DeleteFunc(slices.Clone(t.rows), func(r Row) bool { return slices.Contains(ids, r.ID) })
	return t
}

// maybeOf says whether who asked for some of it may be owner alone, as
// far as its rows tell: a bot may have acted for them, and the run whose
// calls were answered may be one of their chat.
func (t thing) maybeOf(owner string) bool {
	return slices.ContainsFunc(t.rows, func(r Row) bool { return r.Of == OfCall || r.FromBot || r.From == "" || r.From == owner })
}

// work is what the bot is told of t, in the conversation garam named.
func (t thing) work(conversation string) message.GivenWork {
	w := message.GivenWork{Conversation: conversation}
	if t.calls() {
		for _, r := range t.rows {
			w.Calls = append(w.Calls, r.Call)
		}
		return w
	}
	w.Thing, w.On = t.rows[0].Link, message.GivenTask
	if strings.Contains(w.Thing, inPage) {
		w.On = message.GivenPage
	}
	for _, r := range t.rows {
		if r.Of == OfComment {
			w.Comments++
		} else {
			w.Changes++
		}
	}
	return w
}

// Kind is the kind of one the owner chose.
type Kind string

// Who an owner may choose.
const (
	KindPerson Kind = "person"
	KindTeam   Kind = "team"
	KindBot    Kind = "bot"
)

// Chosen is one whose work starts the bot: a person, whoever is in a
// team, or a bot. The people who asked that bot are asked of too.
type Chosen struct {
	// ID is their GRN.
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
}

// chosenMost is how many an owner may choose for one bot.
const chosenMost = 40

// ErrChosen is a choice of nobody, of too many, or of what is none of
// the kinds.
var ErrChosen = errorx.New(errorx.KindInvalidArgument, "choose between 1 and 40 people, teams and bots, or everybody")

// Setting is whose work starts a bot by itself, off until its owner turns
// it on.
type Setting struct {
	On bool `json:"on"`
	// Everybody says everybody who may write to the bot, and Chosen names
	// them where it is not.
	Everybody bool     `json:"everybody"`
	Chosen    []Chosen `json:"chosen"`
}

func (s Setting) valid() error {
	if !s.On || s.Everybody {
		return nil
	}
	if len(s.Chosen) == 0 || len(s.Chosen) > chosenMost {
		return ErrChosen
	}
	for _, c := range s.Chosen {
		if !strings.HasPrefix(c.ID, "grn:") || !slices.Contains([]Kind{KindPerson, KindTeam, KindBot}, c.Kind) {
			return ErrChosen
		}
	}
	return nil
}

// Kept is a bot's setting as this PC keeps it.
type Kept struct {
	Setting

	// Basis is what the bot reached its model by when the owner turned
	// it on. Another turns it off.
	Basis string
	// Told says the owner was told that work waits while it is off.
	Told bool
}

// Repository keeps the settings.
type Repository interface {
	// Of is the setting of bot, the zero one where none is kept.
	Of(ctx context.Context, bot string) (Kept, error)
	Save(ctx context.Context, bot string, k Kept) error
	// KeepCall keeps that turn of bot asked for the call.
	KeepCall(ctx context.Context, bot, call, turn string) error
	// CallTurn is the turn that asked for the call, empty where none is
	// kept.
	CallTurn(ctx context.Context, bot, call string) (string, error)
	// Forget drops what is kept of bot.
	Forget(ctx context.Context, bot string) error
}

// Bot is a registered bot this PC runs.
type Bot struct {
	ID           string
	Organization string
	Slug         string
}

// Bots answers the bots of this PC that work at an organization.
type Bots interface {
	Working(ctx context.Context) ([]Bot, error)
	// Basis is what the bot reaches its model by: its engine, whose
	// models that runs, and whether on a key or on somebody's sign-in.
	Basis(ctx context.Context, bot string) (string, error)
	// Isolated says whether the bot runs isolated, false where that
	// cannot be told.
	Isolated(ctx context.Context, bot string) bool
}

// Platform is garam, read as the bots' owner.
type Platform interface {
	// Owner is the GRN of who is signed in.
	Owner(ctx context.Context) (string, error)
	// Given lists the rows of a bot's Inbox that started nothing yet.
	Given(ctx context.Context, organization, slug string) ([]Row, error)
	// InTeam lists the GRNs of who is in the team of that GRN.
	InTeam(ctx context.Context, organization, team string) ([]string, error)
}

// Runs is the part of [botrun.Service] that given work begins by.
type Runs interface {
	BeginGiven(ctx context.Context, bot string, rows []string, outside bool) (turn string, held botrun.Held, err error)
	EndGiven(ctx context.Context, bot, turn string, how botrun.Ending) error
}

// Turns is the part of [message.Service] that given work is done in.
type Turns interface {
	MayBeginGiven(ctx context.Context, bot string, lateSince time.Time) (bool, error)
	StartGiven(ctx context.Context, bot, turn string, work message.GivenWork, outside bool) error
	UnbegunGiven(ctx context.Context, bot string) ([]message.UnbegunGiven, error)
	StopWork(ctx context.Context, turn string) error
}
