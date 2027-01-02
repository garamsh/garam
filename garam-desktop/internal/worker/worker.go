// Package worker holds the workers a bot starts (ADR-0505 decisions 8
// to 20): what each was asked, the turns it was given, how it stands and
// what it was handed. A value of a secret has no place in any of it.
package worker

import (
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// State is how a worker stands (ADR-0505 decision 23).
type State string

// The states of a worker.
const (
	StateWorking   State = "working"
	StateWaiting   State = "waiting"
	StateAsking    State = "asking"
	StateDone      State = "done"
	StateFailed    State = "failed"
	StateStopped   State = "stopped"
	StateDismissed State = "dismissed"
)

// Why goes with a state: what a worker waits for, why it failed, who
// stopped or dismissed it. A failure may say why in words of its own.
type Why string

// What a waiting worker waits for.
const (
	WhyRoom        Why = "room"
	WhyUsageLimit  Why = "usage_limit"
	WhySignIn      Why = "sign_in"
	WhyStopSwitch  Why = "stop_switch"
	WhyLeadStopped Why = "lead_stopped"
	// WhyCopying is a worker whose copies are being made.
	WhyCopying Why = "copying"
)

// Why a worker failed, where garam knows it by name.
const (
	WhyMemory   Why = "memory"
	WhyTooLong  Why = "too_long"
	WhyEngine   Why = "engine"
	WhyKeyLimit Why = "key_limit"
	// WhyBotGone is a side Bot the PC holds no longer.
	WhyBotGone Why = "bot_gone"
	// WhyRefused is a turn garam refuses to begin or stops: its run, or
	// the lead's it is split from, is over or may not be.
	WhyRefused Why = "refused"
)

// Who ended a worker's work or the worker.
const (
	WhyByPerson Why = "person"
	WhyByLead   Why = "lead"
	// WhyIdle dismisses a worker nobody spoke to (decision 12).
	WhyIdle Why = "idle"
)

// Status is a worker's state with what goes with it. Until is when a
// usage limit ends, zero where that is not known. Since is when the
// worker came to stand so.
type Status struct {
	State State
	Why   Why
	Until time.Time
	Since time.Time
}

// EventKind names what happens to a worker.
type EventKind string

// What happens to a worker.
const (
	// EventQueued is a turn that waits to be given.
	EventQueued EventKind = "queued"
	// EventBegan is a turn at work.
	EventBegan EventKind = "began"
	// EventHeld is a wait, with what for.
	EventHeld EventKind = "held"
	// EventAsked is a turn that ended with a question to the lead.
	EventAsked EventKind = "asked"
	// EventFinished is a turn that ended without one.
	EventFinished EventKind = "finished"
	// EventFailed is work that cannot go on, with why.
	EventFailed EventKind = "failed"
	// EventStopped is a turn ended from outside, with by whom.
	EventStopped EventKind = "stopped"
	// EventDismissed ends the worker, with by whom.
	EventDismissed EventKind = "dismissed"
)

// Event is one thing that happens to a worker.
type Event struct {
	Kind  EventKind
	Why   Why
	Until time.Time
}

// Errors of the workers.
var (
	ErrUnknown = errorx.New(errorx.KindNotFound, "there is no such worker")
	// ErrAsked is a second question of one turn.
	ErrAsked     = errorx.New(errorx.KindFailedPrecondition, "you have asked in this turn already: end it")
	ErrNameTaken = errorx.New(errorx.KindAlreadyExists, "a worker of this chat has that name")
	// ErrState is what cannot happen to a worker as it stands.
	ErrState = errorx.New(errorx.KindFailedPrecondition, "the worker does not stand so that this can happen")
	// ErrHeld is a start while a lead's workers are held from starting.
	ErrHeld = errorx.New(errorx.KindFailedPrecondition, "the bot is being changed: start the worker once it is")
	// ErrLeadChanged is a start's answer where its bot was deleted,
	// made again or had its isolation switched since the task began.
	ErrLeadChanged = errorx.New(errorx.KindFailedPrecondition,
		"the bot was changed since this task began: start the worker in a new one")
	// ErrInvalid is a worker or a turn that may not be kept as it is.
	ErrInvalid = errorx.New(errorx.KindInvalidArgument, "not a worker's")
)

// Next answers how a worker that stands at s stands after e, or
// ErrState. It is the one place a state comes from.
func Next(s Status, e Event, at time.Time) (Status, error) {
	to := Status{Since: s.Since}
	inTurn := s.State == StateWorking || s.State == StateWaiting
	switch {
	case s.State == StateDismissed:
		return s, ErrState
	case e.Kind == EventQueued && inTurn:
		return s, nil
	case e.Kind == EventQueued:
		to.State, to.Why = StateWaiting, WhyRoom
	case e.Kind == EventBegan && inTurn:
		to.State = StateWorking
	case e.Kind == EventHeld && inTurn && waits(e.Why):
		to.State, to.Why = StateWaiting, e.Why
		if e.Why == WhyUsageLimit {
			to.Until = e.Until
		}
	case e.Kind == EventAsked && inTurn:
		to.State = StateAsking
	case e.Kind == EventFinished && inTurn:
		to.State = StateDone
	case e.Kind == EventFailed && inTurn && e.Why != "":
		to.State, to.Why = StateFailed, e.Why
	case e.Kind == EventStopped && (e.Why == WhyByPerson || e.Why == WhyByLead):
		// Nothing of one whose turns are over is left to stop.
		if !inTurn && s.State != StateAsking {
			return s, nil
		}
		to.State, to.Why = StateStopped, e.Why
	case e.Kind == EventDismissed && (e.Why == WhyByLead || e.Why == WhyIdle || e.Why == WhyByPerson):
		to.State, to.Why = StateDismissed, e.Why
	default:
		return s, ErrState
	}
	if to.State != s.State || to.Why != s.Why || !to.Until.Equal(s.Until) {
		to.Since = at
	}
	return to, nil
}

func waits(why Why) bool {
	switch why {
	case WhyRoom, WhyUsageLimit, WhySignIn, WhyStopSwitch, WhyLeadStopped, WhyCopying:
		return true
	}
	return false
}

// Ending is the event a turn ends with: a failure where failed says why,
// else a question where the lead has one of the turn's to answer.
func Ending(failed Why, asked bool) Event {
	switch {
	case failed != "":
		return Event{Kind: EventFailed, Why: failed}
	case asked:
		return Event{Kind: EventAsked}
	}
	return Event{Kind: EventFinished}
}

// BeginnerKind is who began the turn that started a worker (decision 8).
type BeginnerKind = message.BeginnerKind

// The beginners of a worker. BeginnerGiven is work the owner alone asked
// for in their organization.
const (
	BeginnerOwner      = message.BeginnerOwner
	BeginnerAutomation = message.BeginnerAutomation
	BeginnerBot        = message.BeginnerBot
	BeginnerGiven      = message.BeginnerGiven
)

// Beginner is a beginner.
type Beginner = message.Beginner

// ItemKind is what a worker was handed.
type ItemKind string

// The kinds of what a worker was handed.
const (
	ItemSecret    ItemKind = "secret"
	ItemConnector ItemKind = "connector"
	// ItemConnection is a connection of the bot's organization.
	ItemConnection ItemKind = "connection"
)

// Item is a secret, a connector or a connection the lead picked for a
// worker, by its ID and name.
type Item struct {
	Kind ItemKind
	ID   string
	Name string
}

// Clone is a copy of a repository in a worker's folder (decision 13).
// Base is the commit it came with, and Taken the last the lead took.
type Clone struct {
	Folder string
	Name   string
	Branch string
	Base   string
	Taken  string
}

// Worker is one worker of a bot.
type Worker struct {
	ID  string
	Bot string
	// Chat is the lead's chat it is of. The first chat's ID is the bot's.
	Chat string
	// SideBot is the name of its Bot at the daemon.
	SideBot string
	Name    string
	Work    string
	Model   string
	Status
	// Marks are its marks of outside words (decision 17). They are only
	// ever added to.
	Marks message.Marks

	// What follows is as the worker started and is never changed.

	// StartedBy is the lead's turn that started it.
	StartedBy string
	Beginner  Beginner
	// HeldAny says it was handed anything at all.
	HeldAny bool
	// Isolation is how its lead's isolation stood (decision 19).
	Isolation string
	// LeadIdentity is the daemon's for its lead when it was started,
	// and empty where the daemon gave none. A bot made again under the
	// name has another, and none of this one's workers.
	LeadIdentity string
	// SplitFrom is garam's run of given work that its runs are split from
	// (ADR-0505 decision 22), empty for a worker of no given work.
	SplitFrom string
	Created   time.Time

	// Spoken is when somebody last gave it words.
	Spoken time.Time
	// Kept is the size of the files its dismissal left behind, nil where
	// none were kept.
	Kept *int64
	// Unread says that no check of its folder has answered since it was
	// dismissed, so that Kept says nothing of what is there.
	Unread bool
	// FilesSeen is when files outside its repositories were first found.
	FilesSeen time.Time
	// Removing says that a removal of its folder was asked for.
	Removing bool
	// IdleFrom is when its lead's stop or the stop switch last held it.
	IdleFrom time.Time
	// Untold says that its chat is still to be told it was dismissed.
	Untold bool
	Given  []Item
	Clones []Clone
	// Left is what the check of a dismissal found in a folder that stays.
	// It is not kept.
	Left *Unsaved
}

// Uncopied says whether a copy of w's is still to be made.
func (w Worker) Uncopied() bool {
	return slices.ContainsFunc(w.Clones, func(c Clone) bool { return c.Base == "" })
}

// Check answers ErrInvalid for a worker that may not be started.
func (w Worker) Check() error {
	named := w.ID != "" && w.Bot != "" && w.Chat != "" && w.SideBot != "" && w.Name != "" && w.StartedBy != ""
	if !named || w.Work == "" {
		return errorx.Wrap(ErrInvalid, "a worker has an ID, a bot, a chat, a side Bot, a name, work and a starting turn")
	}
	switch w.Beginner.Kind {
	case BeginnerOwner:
		if w.Beginner.ID != "" {
			return errorx.Wrap(ErrInvalid, "the owner as beginner has no ID")
		}
	case BeginnerAutomation, BeginnerBot, BeginnerGiven:
		if w.Beginner.ID == "" {
			return errorx.Wrap(ErrInvalid, "a beginner other than the owner has an ID")
		}
	default:
		return errorx.Wrap(ErrInvalid, "no such beginner")
	}
	// A marked worker works with nobody watching (decision 17), and no
	// automation's list names a secret (decision 8).
	if w.Marks.Outside() && len(w.Given) > 0 {
		return errorx.Wrap(ErrInvalid, "a marked worker is given nothing")
	}
	for _, i := range w.Given {
		if i.Kind != ItemSecret && i.Kind != ItemConnector && i.Kind != ItemConnection {
			return errorx.Wrap(ErrInvalid, "no such item")
		}
		if i.Kind == ItemSecret && w.Beginner.Kind == BeginnerAutomation {
			return errorx.Wrap(ErrInvalid, "an automation gives no secret")
		}
	}
	return nil
}

// TurnState is where a turn of a worker stands.
type TurnState string

// The states of a turn.
const (
	TurnQueued TurnState = "queued"
	TurnGiven  TurnState = "given"
	TurnEnded  TurnState = "ended"
	// TurnDropped is one that was never given: its worker was stopped or
	// dismissed first.
	TurnDropped TurnState = "dropped"
)

// Turn is one turn of a worker. ID is also that of the message that
// gives it to the side Bot.
type Turn struct {
	// Place is its place in the order turns were queued.
	Place  int64
	ID     string
	Worker string
	Words  string
	State  TurnState
	Queued time.Time
	Began  time.Time
	// Ran is how long it ran before it was last taken back, zero where
	// it never was.
	Ran    time.Duration
	Ended  time.Time
	Result string
	// Failed says why the turn failed, empty where it did not. The
	// worker may stand otherwise by now, with its next turn waiting.
	Failed Why
	// Told says the lead was told how it ended.
	Told bool
}

// Question is what a worker asked its lead in a turn.
type Question struct {
	ID       string
	Worker   string
	Turn     string
	Text     string
	Asked    time.Time
	Answer   string
	Answered time.Time
}
