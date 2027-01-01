// Package task holds the rules of a task that every keeper of one
// shares: its stages and moves and whose each is, the questions asked
// with it and their answers, the comments on it, the errand a bot does
// it on, what it was made from and its limits (ADR-0475).
// garam-server's platform and the desktop app's personal store both
// apply them, so a task answers the same wherever it is kept.
//
// People are identifiers as their keeper holds them, empty where a task
// names nobody. A keeper decides who reads a task and checks that
// whoever a task names may be named.
package task

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// The refusals of a move on a task.
var (
	ErrNoAssignee = errorx.NewWithCode(errorx.KindInvalidArgument, "task.no_assignee",
		"a task has an assignee", nil)
	ErrMove = errorx.NewWithCode(errorx.KindInvalidArgument, "task.move",
		"the task's status does not take that move", nil)
	ErrParty = errorx.NewWithCode(errorx.KindPermissionDenied, "task.party",
		"the move is another party's of the task", nil)
	ErrTo = errorx.NewWithCode(errorx.KindInvalidArgument, "task.to",
		"the move names who the task goes to, and that is not whoever makes it", nil)
	ErrNote = errorx.NewWithCode(errorx.KindInvalidArgument, "task.note",
		"the move says why in a note, and only an assign and an ask carry a question", nil)
)

// Status is where the work on a task stands.
type Status string

// The statuses. `review` waits on a person and `waiting` on something
// outside.
const (
	StatusPlanned Status = "planned"
	StatusDoing   Status = "doing"
	StatusWaiting Status = "waiting"
	StatusReview  Status = "review"
	StatusDone    Status = "done"
)

// Statuses are the statuses, in order.
var Statuses = []Status{StatusPlanned, StatusDoing, StatusWaiting, StatusReview, StatusDone}

// Stage is where a task stands for whoever looks at it: the five words
// a list groups by. It is worked out and kept nowhere.
type Stage string

// The stages, in the order a list shows them.
const (
	// StageYours is a task whose turn is the viewer's.
	StageYours Stage = "yours"
	// StageDelivered is a task its assignee has not taken up.
	StageDelivered Stage = "delivered"
	// StageDoing is a task being done.
	StageDoing Stage = "doing"
	// StageWaiting is a task waiting on something or on someone else.
	StageWaiting Stage = "waiting"
	// StageDone is a task that is done.
	StageDone Stage = "done"
)

// Stages are the stages, in order.
var Stages = []Stage{StageYours, StageDelivered, StageDoing, StageWaiting, StageDone}

// Task is who is in a task and where it stands.
type Task struct {
	Status      Status
	Assignee    string
	Accountable string
	// Next is whoever a task in review waits on.
	Next string
	// RequestedBy is whoever first gave the task to someone.
	RequestedBy string
}

// Move is one step a party takes on a task.
type Move string

// The moves.
const (
	// MoveAssign gives the task to someone, who has not taken it up.
	MoveAssign Move = "assign"
	// MoveTake is the assignee starting on it.
	MoveTake Move = "take"
	// MoveProgress is the assignee saying how it goes.
	MoveProgress Move = "progress"
	// MoveWait is the assignee waiting on something outside.
	MoveWait Move = "wait"
	// MoveAsk is the assignee needing someone's answer to go on. Its
	// keeper takes back the questions a later change leaves behind, as
	// [Task.Withdraws] says.
	MoveAsk Move = "ask"
	// MoveReturn is the assignee giving it back, with the reason.
	MoveReturn Move = "return"
	// MoveFinish is the task being done.
	MoveFinish Move = "finish"
	// MoveReopen is a task that was done being delivered again.
	MoveReopen Move = "reopen"
)

// party is what a principal is to a task.
type party uint8

const (
	partyAssignee party = 1 << iota
	partyRequester
)

// moveRule is what a move asks of the task and of whoever makes it. A
// move with no from is taken at every status.
type moveRule struct {
	from []Status
	by   party
	to   Status
	// note is that the move carries one.
	note bool
}

var open = []Status{StatusPlanned, StatusDoing, StatusWaiting}

// moves are the rules of every move but assign, which [Task.assign]
// holds.
var moves = map[Move]moveRule{
	MoveTake:     {from: []Status{StatusPlanned, StatusWaiting, StatusReview}, by: partyAssignee, to: StatusDoing},
	MoveProgress: {from: []Status{StatusDoing}, by: partyAssignee, to: StatusDoing, note: true},
	MoveWait:     {from: []Status{StatusPlanned, StatusDoing}, by: partyAssignee, to: StatusWaiting, note: true},
	MoveAsk:      {from: open, by: partyAssignee, to: StatusReview},
	MoveReturn:   {from: open, by: partyAssignee, to: StatusReview, note: true},
	MoveFinish:   {from: append(slices.Clone(open), StatusReview), by: partyAssignee | partyRequester, to: StatusDone},
	MoveReopen:   {from: []Status{StatusDone}, by: partyAssignee | partyRequester, to: StatusPlanned},
}

// Moves are the moves, in the order a client offers them.
var Moves = []Move{
	MoveTake, MoveProgress, MoveWait, MoveAsk, MoveReturn, MoveFinish, MoveReopen, MoveAssign,
}

// New is the task who gives to, which is themselves where they keep it.
// Whoever gives it is the one who asked for it.
func New(who, to string) (Task, error) {
	if who == "" || to == "" {
		return Task{}, ErrTo
	}
	return Task{Status: StatusPlanned, Assignee: to, RequestedBy: who}, nil
}

// status is the task's status, planned where it names none.
func (t Task) status() Status {
	if t.Status == "" {
		return StatusPlanned
	}
	return t.Status
}

// Turn is whoever the task waits on now: its assignee until they take
// it up, whoever it asks in review, and nobody otherwise.
func (t Task) Turn() string {
	switch t.status() {
	case StatusPlanned:
		return t.Assignee
	case StatusReview:
		return t.Next
	default:
		return ""
	}
}

// StageFor is where the task stands for viewer.
func (t Task) StageFor(viewer string) Stage {
	if viewer != "" && t.Turn() == viewer {
		return StageYours
	}
	switch t.status() {
	case StatusDone:
		return StageDone
	case StatusDoing:
		return StageDoing
	case StatusPlanned:
		return StageDelivered
	default:
		return StageWaiting
	}
}

// Calls reports whether the task counts in viewer's number: it is their
// turn, and it is not one they gave themselves and have yet to begin.
// asked is that a question the viewer answers is open, which counts
// whoever gave the task.
func (t Task) Calls(viewer string, asked bool) bool {
	return t.StageFor(viewer) == StageYours &&
		(asked || t.status() != StatusPlanned || t.RequestedBy != viewer)
}

// Parties are the people the task names, each once: its assignee,
// whoever asked for it, whoever is accountable and whoever it waits on.
// Those asked in it and the readers added are in the task too, and its
// keeper knows them.
func (t Task) Parties() []string {
	out := []string{}
	for _, who := range []string{t.Assignee, t.RequestedBy, t.Accountable, t.Next} {
		if who != "" && !slices.Contains(out, who) {
			out = append(out, who)
		}
	}
	return out
}

// Writes reports whether who may give the task on and write its title,
// text, due date, links and readers: its assignee, whoever asked for it
// and whoever is accountable, and not who is only asked or added to
// read.
func (t Task) Writes(who string) bool {
	return t.parties(who) != 0
}

// Deletes reports whether who may delete the task: whoever asked for it
// or is accountable.
func (t Task) Deletes(who string) bool {
	return t.parties(who)&partyRequester != 0
}

// SetsAccountable reports whether who may name who is accountable for
// the task, or take them off: whoever asked for it or is accountable.
// They alone delete it, so they alone say who else may (ADR-0486).
func (t Task) SetsAccountable(who string) bool {
	return t.parties(who)&partyRequester != 0
}

// parties is what who is to the task. Whoever answers for it is a party
// as whoever asked for it is.
func (t Task) parties(who string) party {
	var p party
	if who == "" {
		return p
	}
	if who == t.Assignee {
		p |= partyAssignee
	}
	if who == t.RequestedBy || who == t.Accountable {
		p |= partyRequester
	}
	return p
}

// MovesOf are the moves who may make now, in the order of [Moves]. A
// return is not among them where who asked for the task themselves.
func (t Task) MovesOf(who string) []Move {
	out := []Move{}
	for _, m := range Moves {
		if m == MoveAssign {
			if t.Assignee != "" && t.Writes(who) {
				out = append(out, m)
			}
			continue
		}
		rule := moves[m]
		if t.Assignee != "" && slices.Contains(rule.from, t.status()) && t.parties(who)&rule.by != 0 && !(m == MoveReturn && t.RequestedBy == who) {
			out = append(out, m)
		}
	}
	return out
}

// Apply is the task after who makes the move m. to is whom an assign
// gives it to and whom an ask asks; an ask that names nobody, and a
// return, go to whoever asked for the task. Apply does not say whether
// to may be named, which the task's keeper checks.
func (t Task) Apply(m Move, who, to string) (Task, error) {
	if t.Assignee == "" {
		return Task{}, ErrNoAssignee
	}
	if m == MoveAssign {
		return t.assign(who, to)
	}
	rule, ok := moves[m]
	if !ok {
		return Task{}, ErrMove
	}
	if t.parties(who)&rule.by == 0 {
		return Task{}, ErrParty
	}
	if !slices.Contains(rule.from, t.status()) {
		return Task{}, ErrMove
	}
	if to != "" && m != MoveAsk {
		return Task{}, ErrTo
	}
	t.Status, t.Next = rule.to, ""
	if rule.to == StatusReview {
		if to == "" {
			to = t.RequestedBy
		}
		if to == "" || to == who {
			return Task{}, ErrTo
		}
		t.Next = to
	}
	return t, nil
}

// assign gives the task on. Whoever first gave it stays the one who
// asked for it, and a task that is done stays done.
func (t Task) assign(who, to string) (Task, error) {
	if !t.Writes(who) {
		return Task{}, ErrParty
	}
	if to == "" {
		return Task{}, ErrTo
	}
	if t.RequestedBy == "" {
		t.RequestedBy = who
	}
	t.Assignee = to
	if t.status() != StatusDone {
		t.Status, t.Next = StatusPlanned, ""
	}
	return t, nil
}

// Answers reports whether who may answer an open question askedBy asked
// with the task: in review, whoever it waits on answers what the
// assignee asked, and otherwise the assignee answers what others asked.
// They need only read the task, nobody answers in their place, and
// nobody answers their own question or one of a task that is done.
func (t Task) Answers(who, askedBy string) bool {
	if t.Assignee == "" || who == "" || who == askedBy {
		return false
	}
	switch t.status() {
	case StatusDone:
		return false
	case StatusReview:
		return who == t.Next && askedBy == t.Assignee
	default:
		return who == t.Assignee
	}
}

// Answered is the task after who answered askedBy's question and no
// other one who [Task.Answers] is open: the assignee's turn again where
// they had asked, and otherwise the turn of whoever asked for the task,
// or of askedBy where the assignee asked for it themselves.
func (t Task) Answered(who, askedBy string) (Task, error) {
	if t.Assignee == "" {
		return Task{}, ErrNoAssignee
	}
	if !t.Answers(who, askedBy) {
		return Task{}, ErrParty
	}
	if t.status() == StatusReview {
		t.Status, t.Next = StatusPlanned, ""
		return t, nil
	}
	t.Status, t.Next = StatusReview, t.RequestedBy
	if t.Next == "" || t.Next == who {
		t.Next = askedBy
	}
	return t, nil
}

// Withdraws reports whether the change that left t as after takes back
// an open question askedBy asked. A task that goes to someone else
// takes back every one of them, so that nobody answers what another was
// asked. One that leaves review takes back what its assignee asked
// (ADR-0380).
func (t Task) Withdraws(after Task, askedBy string) bool {
	if t.Assignee == "" {
		return false
	}
	if t.Assignee != after.Assignee {
		return true
	}
	return askedBy == t.Assignee && t.status() == StatusReview && after.status() != StatusReview
}

// Withdrawn is the task after askedBy took back a question nobody had
// answered: an assignee who no longer asks goes on with it, and any
// other question leaves the task where it was.
func (t Task) Withdrawn(askedBy string) Task {
	if t.Assignee != "" && t.status() == StatusReview && askedBy == t.Assignee {
		t.Status, t.Next = StatusDoing, ""
	}
	return t
}

// CheckSaid refuses what a move says where it says too much or too
// little: an ask asks a question, an assign may, and no other move
// does, and a move that must say why carries a note.
func (m Move) CheckSaid(note string, ask *Question) error {
	if utf8.RuneCountInString(note) > MaxNoteRunes || !text(note) ||
		m == MoveAsk && ask == nil || ask != nil && m != MoveAsk && m != MoveAssign ||
		moves[m].note && strings.TrimSpace(note) == "" {
		return ErrNote
	}
	if ask != nil {
		return ask.Check()
	}
	return nil
}
