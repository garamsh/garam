package document

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// A personal Cowork keeps its owner's and their bots' tasks by
// lib/cowork's rules, with participant IDs in place of GRNs (ADR-0377
// decision 18). This file holds what is kept beside a page and what a
// write that is no move leaves; TaskService holds the moves.

// The refusals of a personal task beside lib/cowork's, under the codes
// the platform answers the same with.
var (
	ErrServerProperty = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.server_property",
		"next, requested_by and origin change by a task's moves alone", nil)
	ErrTaskMoved = errorx.NewWithCode(errorx.KindAlreadyExists, "cowork.task_moved",
		"the task has moved since the move this one names", nil)
	ErrAnswered = errorx.NewWithCode(errorx.KindAlreadyExists, "cowork.answered",
		"the question has its answer", nil)
	ErrQuestionWithdrawn = errorx.NewWithCode(errorx.KindAlreadyExists, "cowork.question_withdrawn",
		"the question was taken back", nil)
	ErrUnknownQuestion = errorx.New(errorx.KindNotFound, "there is no such question")
)

// serverProperties are the properties a task's moves alone write.
var serverProperties = []cowork.PropertyID{cowork.PropertyNext, cowork.PropertyRequestedBy, cowork.PropertyOrigin}

// CheckServerProperties refuses a node's properties, or a drawer's
// fields, that name one a task's moves alone write (ADR-0377 decision 7).
func CheckServerProperties(p Properties, d *Drawer) error {
	for _, id := range serverProperties {
		if _, ok := p[string(id)]; ok {
			return ErrServerProperty
		}
		if d != nil && slices.ContainsFunc(d.Fields, func(f Field) bool { return f.Name == string(id) }) {
			return ErrServerProperty
		}
	}
	return nil
}

// What a move record says happened, beside lib/cowork's moves.
const (
	movedAnswer   = "answer"
	movedWithdraw = "withdraw"
	movedUnassign = "unassign"
	movedChange   = "change"
)

// The kinds of notice (ADR-0377 decision 17).
const (
	NoticeMentioned = "mentioned"
	NoticeAssigned  = "assigned"
	NoticeReview    = "review"
	NoticeDone      = "done"
)

// TaskRecord is what is kept beside a page, sealed with it: what
// happened to the task, its questions, and each participant's "later"
// and notice. People are participant IDs.
type TaskRecord struct {
	Moves     []MoveRecord            `json:"moves,omitempty"`
	Questions []QuestionRecord        `json:"questions,omitempty"`
	Later     map[string]time.Time    `json:"later,omitempty"`
	Notices   map[string]NoticeRecord `json:"notices,omitempty"`
	DoneAt    *time.Time              `json:"doneAt,omitempty"`
}

// MoveRecord is one thing that happened to a task.
type MoveRecord struct {
	ID     string        `json:"id"`
	Move   string        `json:"move"`
	By     string        `json:"by"`
	At     time.Time     `json:"at"`
	Status cowork.Status `json:"status"`
	To     string        `json:"to,omitempty"`
	Note   string        `json:"note,omitempty"`
	// Question is the one the move sent, answered or took back.
	Question string `json:"question,omitempty"`
}

// QuestionRecord is a question as it was sent, which never changes, and
// what became of it: one answer, or taken back.
type QuestionRecord struct {
	ID          string          `json:"id"`
	Question    cowork.Question `json:"question"`
	By          string          `json:"by"`
	At          time.Time       `json:"at"`
	WithdrawnAt *time.Time      `json:"withdrawnAt,omitempty"`
	Answer      *AnswerRecord   `json:"answer,omitempty"`
}

func (q QuestionRecord) open() bool { return q.Answer == nil && q.WithdrawnAt == nil }

// AnswerRecord is the one answer to a question: a button by its place,
// or words.
type AnswerRecord struct {
	Button *int      `json:"button,omitempty"`
	Words  string    `json:"words,omitempty"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

// NoticeRecord is the latest thing a page tells one participant, and
// when they read it.
type NoticeRecord struct {
	ID     string     `json:"id"`
	Kind   string     `json:"kind"`
	By     string     `json:"by"`
	At     time.Time  `json:"at"`
	ReadAt *time.Time `json:"readAt,omitempty"`
}

// TaskDate is a day or a time a task is due, with its end where it has
// one.
type TaskDate struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
}

// TaskPage is a page of the personal Cowork as its tasks are read and
// written.
type TaskPage struct {
	ID    string
	Title string
	// Body is the markdown of a page that has one, to which a question
	// appends its line.
	Body   string
	Kind   cowork.PageKind
	Task   cowork.Task
	Due    *TaskDate
	Origin string
	// Trashed is a page in the trash, which takes no move.
	Trashed bool
	Record  TaskRecord
}

// TaskPages is the store of the pages tasks are. disk.Store is it. The
// functions it is given run while it is held, so what they read is what
// is written over, and an error of theirs keeps nothing.
type TaskPages interface {
	// TaskPages answers every page outside the trash and the bots' memory
	// that is a task or has a record.
	TaskPages(ctx context.Context) ([]TaskPage, error)
	// TaskPage answers one page. One in the bots' memory, or none, is
	// ErrUnknownNode.
	TaskPage(ctx context.Context, id string) (TaskPage, error)
	ChangeTaskPage(ctx context.Context, editor, id string, change func(*TaskPage) error) (TaskPage, error)
	// MakeTaskPage makes a page under parent, the top where empty, named
	// title or title with a number where that is taken.
	MakeTaskPage(ctx context.Context, author, parent, title, body string, change func(*TaskPage) error) (TaskPage, error)
}

// Written is the task after editor wrote a page's values or body by
// something that is no move, and records what that did: was is the task
// before and now as the write set it. A status or an assignee set so is
// a move too (ADR-0377 decision 3), and the values a move alone writes
// stay as was holds them (decision 7).
func (r *TaskRecord) Written(was, now cowork.Task, mentions []string, editor string, at time.Time) cowork.Task {
	now.Next, now.RequestedBy = was.Next, was.RequestedBy
	for _, who := range mentions {
		r.notice(who, NoticeMentioned, editor, at)
	}
	if !was.Is() && !now.Is() || was.Assignee == now.Assignee && statusOf(was) == statusOf(now) {
		return now
	}
	kind, to := movedChange, ""
	switch {
	case !now.Is():
		kind, now.RequestedBy, now.Next = movedUnassign, "", ""
	case was.Assignee != now.Assignee:
		to = now.Assignee
	}
	if now.Is() && now.RequestedBy == "" {
		now.RequestedBy = editor
	}
	switch {
	case !now.Is() || statusOf(now) != cowork.StatusReview:
		now.Next = ""
	case statusOf(was) != cowork.StatusReview:
		now.Next = now.RequestedBy
	}
	r.moved(was, now, MoveRecord{Move: kind, By: editor, At: at, To: to})
	return now
}

func statusOf(t cowork.Task) cowork.Status {
	if t.Status == "" {
		return cowork.StatusPlanned
	}
	return t.Status
}

// moved records m, which left was as now: what the assignee asked and
// nobody answered is withdrawn where the task leaves review, another's
// "later" ends, and whom the change calls on is told.
func (r *TaskRecord) moved(was, now cowork.Task, m MoveRecord) {
	m.ID, m.Status = uuid.NewString(), statusOf(now)
	left := statusOf(was) == cowork.StatusReview &&
		(statusOf(now) != cowork.StatusReview || was.Assignee != now.Assignee)
	if left && m.Move != movedAnswer {
		for i, q := range r.Questions {
			if q.open() && q.By == was.Assignee {
				r.Questions[i].WithdrawnAt = &m.At
			}
		}
	}
	r.Moves = append(r.Moves, m)
	for who := range r.Later {
		if who != m.By {
			delete(r.Later, who)
		}
	}
	switch {
	case statusOf(now) != cowork.StatusDone:
		r.DoneAt = nil
	case statusOf(was) != cowork.StatusDone:
		r.DoneAt = &m.At
	}
	if !now.Is() {
		return
	}
	if was.Assignee != now.Assignee {
		r.notice(now.Assignee, NoticeAssigned, m.By, m.At)
	}
	if statusOf(now) == cowork.StatusReview && (statusOf(was) != cowork.StatusReview || was.Next != now.Next) {
		r.notice(now.Next, NoticeReview, m.By, m.At)
		r.notice(now.Accountable, NoticeReview, m.By, m.At)
	}
	if statusOf(now) == cowork.StatusDone && statusOf(was) != cowork.StatusDone {
		r.notice(now.RequestedBy, NoticeDone, m.By, m.At)
		r.notice(now.Accountable, NoticeDone, m.By, m.At)
	}
}

// notice tells who of what by did, in place of what the page told them
// before. Nobody is told of their own change.
func (r *TaskRecord) notice(who, kind, by string, at time.Time) {
	if who == "" || who == by {
		return
	}
	if r.Notices == nil {
		r.Notices = map[string]NoticeRecord{}
	}
	r.Notices[who] = NoticeRecord{ID: uuid.NewString(), Kind: kind, By: by, At: at}
}
