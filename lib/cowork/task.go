package cowork

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// The limits of what a move on a task says.
const (
	// MaxTaskNoteRunes is the longest the note of a move is.
	MaxTaskNoteRunes = 2000
	// MaxQuestionRunes is the longest the question of an ask is.
	MaxQuestionRunes = 200
	// MaxAskOptions is how many answers an ask offers.
	MaxAskOptions = 4
	// MaxAskOptionRunes is the longest an answer an ask offers is.
	MaxAskOptionRunes = 50
)

// The refusals of a move on a task.
var (
	ErrTask = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.task",
		"a page is a task while it has an assignee", nil)
	ErrTaskMove = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.task_move",
		"the task's status does not take that move", nil)
	ErrTaskParty = errorx.NewWithCode(errorx.KindPermissionDenied, "cowork.task_party",
		"the move is another party's of the task", nil)
	ErrTaskTo = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.task_to",
		"the move names who the task goes to, and that is not whoever makes it", nil)
	ErrTaskNote = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.task_note",
		"the move says why in a note, or asks one question with up to 4 answers", nil)
	ErrOrigin = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.origin",
		"an origin names a message, a comment or a page", nil)
)

// Stage is where a task stands for whoever looks at it: the five words
// the Inbox groups by. It is worked out from the page's values and kept
// nowhere.
type Stage string

// The stages, in the order the Inbox lists them.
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

// Task is what a page's built-in values say of it as a task. The people
// are identifiers as a person value holds them, empty where the page
// names nobody.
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
	// MoveAsk is the assignee needing someone's answer to go on.
	MoveAsk Move = "ask"
	// MoveAnswer is whoever was asked answering.
	MoveAnswer Move = "answer"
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
	partyNext
)

// moveRule is what a move asks of the task and of whoever makes it.
type moveRule struct {
	from []Status
	by   party
	to   Status
	// note is that the move carries one.
	note bool
}

var open = []Status{StatusPlanned, StatusDoing, StatusWaiting}

// moves are the rules of every move but assign, which any writer of the
// page makes.
var moves = map[Move]moveRule{
	MoveTake:     {from: []Status{StatusPlanned, StatusWaiting}, by: partyAssignee, to: StatusDoing},
	MoveProgress: {from: []Status{StatusDoing}, by: partyAssignee, to: StatusDoing, note: true},
	MoveWait:     {from: []Status{StatusPlanned, StatusDoing}, by: partyAssignee, to: StatusWaiting, note: true},
	MoveAsk:      {from: open, by: partyAssignee, to: StatusReview},
	MoveAnswer:   {from: []Status{StatusReview}, by: partyNext | partyRequester, to: StatusPlanned, note: true},
	MoveReturn:   {from: open, by: partyAssignee, to: StatusReview, note: true},
	MoveFinish:   {from: append(slices.Clone(open), StatusReview), by: partyAssignee | partyRequester, to: StatusDone},
	MoveReopen:   {from: []Status{StatusDone}, by: partyAssignee | partyRequester, to: StatusPlanned},
}

// Moves are the moves, in the order a client offers them.
var Moves = []Move{
	MoveTake, MoveProgress, MoveWait, MoveAsk, MoveAnswer, MoveReturn, MoveFinish, MoveReopen, MoveAssign,
}

// Is reports whether the page is a task: it has an assignee.
func (t Task) Is() bool {
	return t.Assignee != ""
}

// status is the task's status, planned where the page has none.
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
	if who == t.Next {
		p |= partyNext
	}
	return p
}

// MaySetNext reports whether who may name whoever the task waits on: a
// party to it. Whoever manages the page may too, which its keeper asks.
func (t Task) MaySetNext(who string) bool {
	return t.parties(who) != 0
}

// MovesOf are the moves who may make now, in the order of [Moves].
// Assign is not among them: any writer of the page may assign it. Nor
// is a return where who asked for the task themselves.
func (t Task) MovesOf(who string) []Move {
	out := []Move{}
	for _, m := range Moves {
		rule, ok := moves[m]
		if ok && t.Is() && slices.Contains(rule.from, t.status()) && t.parties(who)&rule.by != 0 && !(m == MoveReturn && t.RequestedBy == who) {
			out = append(out, m)
		}
	}
	return out
}

// Apply is the task after who makes the move m. to is whom an assign
// gives it to and whom an ask asks; an ask that names nobody, and a
// return, go to whoever asked for the task. Apply does not say whether
// to may read the page, which its keeper checks.
func (t Task) Apply(m Move, who, to string) (Task, error) {
	if m == MoveAssign {
		return t.assign(who, to)
	}
	rule, ok := moves[m]
	if !ok {
		return Task{}, ErrTaskMove
	}
	if !t.Is() {
		return Task{}, ErrTask
	}
	if t.parties(who)&rule.by == 0 {
		return Task{}, ErrTaskParty
	}
	if !slices.Contains(rule.from, t.status()) {
		return Task{}, ErrTaskMove
	}
	if to != "" && m != MoveAsk {
		return Task{}, ErrTaskTo
	}
	t.Status, t.Next = rule.to, ""
	if rule.to == StatusReview {
		if to == "" {
			to = t.RequestedBy
		}
		if to == "" || to == who {
			return Task{}, ErrTaskTo
		}
		t.Next = to
	}
	return t, nil
}

// assign gives the task to someone. Whoever first gives it stays the
// one who asked for it, and a task that is done stays done.
func (t Task) assign(who, to string) (Task, error) {
	if who == "" || to == "" {
		return Task{}, ErrTaskTo
	}
	if !t.Is() || t.RequestedBy == "" {
		t.RequestedBy = who
	}
	t.Assignee = to
	if t.status() != StatusDone {
		t.Status, t.Next = StatusPlanned, ""
	}
	return t, nil
}

// Ask is what an ask asks: one question, what helps answer it, and the
// answers it offers. An answer is not held to them.
type Ask struct {
	Question string   `json:"question"`
	Detail   string   `json:"detail,omitempty"`
	Options  []string `json:"options,omitempty"`
}

func (a Ask) check() error {
	if !phrase(a.Question, MaxQuestionRunes) || utf8.RuneCountInString(a.Detail) > MaxTaskNoteRunes || !text(a.Detail) ||
		len(a.Options) > MaxAskOptions {
		return ErrTaskNote
	}
	seen := map[string]bool{}
	for _, o := range a.Options {
		if seen[o] || !phrase(o, MaxAskOptionRunes) {
			return ErrTaskNote
		}
		seen[o] = true
	}
	return nil
}

// phrase says whether s is 1 to limit characters of text on one line,
// not only spaces.
func phrase(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit && line(s)
}

// CheckSaid refuses what a move says where it says too much or too
// little: an ask carries a question and no other move does, and a move
// that must say why carries a note.
func (m Move) CheckSaid(note string, ask *Ask) error {
	if utf8.RuneCountInString(note) > MaxTaskNoteRunes || !text(note) || (ask != nil) != (m == MoveAsk) ||
		moves[m].note && strings.TrimSpace(note) == "" {
		return ErrTaskNote
	}
	if ask != nil {
		return ask.check()
	}
	return nil
}

// OriginKind is what a task was made from.
type OriginKind string

// The kinds of origin.
const (
	// OriginChat is a message of a chat.
	OriginChat OriginKind = "chat"
	// OriginMail is a mail between a member and a bot.
	OriginMail OriginKind = "mail"
	// OriginOrgMail is a mail an administrator sent to every member.
	OriginOrgMail OriginKind = "org-mail"
	// OriginRoom is a message of a chat room page.
	OriginRoom OriginKind = "room"
	// OriginComment is a comment on a page.
	OriginComment OriginKind = "comment"
	// OriginPage is a page, or one block of it.
	OriginPage OriginKind = "page"
)

// onPage are the kinds of origin a page holds.
var onPage = []OriginKind{OriginRoom, OriginComment, OriginPage}

// Origin is what a task was made from, by ID and never by its words. Its
// keeper checks that whoever makes the task may read it.
type Origin struct {
	Kind OriginKind
	// Page is the page that holds it, for a room's message, a comment, a
	// page and a block.
	Page string
	// ID is the message's, the mail's, the comment's or the block's, and
	// empty for a whole page.
	ID string
}

var originID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)

// ParseOrigin reads the text an origin is kept as: `chat/<id>`,
// `mail/<id>`, `org-mail/<id>`, `room/<page>/<id>`,
// `comment/<page>/<id>`, `page/<page>` or `page/<page>/<block>`.
func ParseOrigin(s string) (Origin, error) {
	parts := strings.Split(s, "/")
	for _, id := range parts[1:] {
		if !originID.MatchString(id) {
			return Origin{}, ErrOrigin
		}
	}
	o := Origin{Kind: OriginKind(parts[0])}
	switch {
	case len(parts) == 2 && slices.Contains([]OriginKind{OriginChat, OriginMail, OriginOrgMail}, o.Kind):
		o.ID = parts[1]
	case len(parts) == 2 && o.Kind == OriginPage:
		o.Page = parts[1]
	case len(parts) == 3 && slices.Contains(onPage, o.Kind):
		o.Page, o.ID = parts[1], parts[2]
	default:
		return Origin{}, ErrOrigin
	}
	return o, nil
}

// String is the text [ParseOrigin] reads.
func (o Origin) String() string {
	parts := []string{string(o.Kind)}
	for _, id := range []string{o.Page, o.ID} {
		if id != "" {
			parts = append(parts, id)
		}
	}
	return strings.Join(parts, "/")
}
