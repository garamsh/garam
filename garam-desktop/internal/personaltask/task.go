// Package personaltask keeps the personal space's tasks beside its
// documents and not in them: each a record sealed under the space's key
// (ADR-0475 decision 19). It applies lib/task's rules and imports
// nothing of the documents.
package personaltask

import (
	"regexp"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

var (
	// ErrUnknown refuses the ID of a task there is none of.
	ErrUnknown = errorx.NewWithCode(errorx.KindNotFound, "task.unknown",
		"there is no such task", nil)
	// ErrIDUsed refuses other words under an ID already used.
	ErrIDUsed = errorx.NewWithCode(errorx.KindAlreadyExists, "task.id",
		"the ID was already used for other words", nil)
	// ErrID refuses an ID that could not name a record.
	ErrID = errorx.NewWithCode(errorx.KindInvalidArgument, "task.id",
		"a task's ID is 1 to 64 letters, digits, - and _", nil)
	// ErrNewer refuses a record a later release wrote, which this one
	// would lose part of by writing it again.
	ErrNewer = errorx.NewWithCode(errorx.KindFailedPrecondition, "task.newer",
		"a newer version of garam wrote this task", nil)
)

// format is the one this release writes, of a task and of the list of
// the pages moved. A release that does not know a field drops it as it
// writes the record again, so once a release has written format 1, a
// field added to either, or to anything under them, raises it.
const format = 1

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Task is one personal task as it is kept. People are participant IDs.
type Task struct {
	Format      int         `json:"format"`
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Text        string      `json:"text,omitempty"`
	Status      task.Status `json:"status"`
	Assignee    string      `json:"assignee"`
	Accountable string      `json:"accountable,omitempty"`
	Next        string      `json:"next,omitempty"`
	RequestedBy string      `json:"requestedBy"`
	Due         *Due        `json:"due,omitempty"`
	Origin      string      `json:"origin,omitempty"`
	Links       []string    `json:"links,omitempty"`
	// Readers read the task beside its parties.
	Readers  []string  `json:"readers,omitempty"`
	Comments []Comment `json:"comments,omitempty"`
	Record
	// Version counts the writes of the task, from 1, and Written is the
	// one that last wrote the title, text, due date, links or readers.
	Version   int       `json:"version"`
	Written   int       `json:"written"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
	// Source is set on a task copied from a page.
	Source *Source `json:"source,omitempty"`
}

// Rules is the task as lib/task decides over it.
func (t Task) Rules() task.Task {
	return task.Task{
		Status: t.Status, Assignee: t.Assignee, Accountable: t.Accountable, Next: t.Next,
		RequestedBy: t.RequestedBy,
	}
}

// Comment is one comment on a task, in Markdown.
type Comment struct {
	ID       string     `json:"id"`
	By       string     `json:"by"`
	Body     string     `json:"body"`
	At       time.Time  `json:"at"`
	EditedAt *time.Time `json:"editedAt,omitempty"`
}

// Due is a day or a time a task is due, with its end where it has one.
type Due struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
}

// Record is what happened to a task, its questions, and each
// participant's "later" and notice.
type Record struct {
	Moves     []Move               `json:"moves,omitempty"`
	Questions []Question           `json:"questions,omitempty"`
	Later     map[string]time.Time `json:"later,omitempty"`
	Notices   map[string]Notice    `json:"notices,omitempty"`
	DoneAt    *time.Time           `json:"doneAt,omitempty"`
}

// Move is one thing that happened to a task.
type Move struct {
	ID       string      `json:"id"`
	Move     string      `json:"move"`
	By       string      `json:"by"`
	At       time.Time   `json:"at"`
	Status   task.Status `json:"status"`
	To       string      `json:"to,omitempty"`
	Note     string      `json:"note,omitempty"`
	Question string      `json:"question,omitempty"`
}

// Question is a question as it was sent and what became of it.
type Question struct {
	ID       string `json:"id"`
	Question Asked  `json:"question"`
	By       string `json:"by"`
	// To is who was asked, who is in the task from then on.
	To          string     `json:"to,omitempty"`
	At          time.Time  `json:"at"`
	WithdrawnAt *time.Time `json:"withdrawnAt,omitempty"`
	Answer      *Answer    `json:"answer,omitempty"`
}

// Asked is the words and buttons of a question. It is task.Question
// under the names the disk has, which a rename there leaves as they are.
type Asked struct {
	Text     string   `json:"text"`
	Context  string   `json:"context,omitempty"`
	Buttons  []Button `json:"buttons,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
}

// Button is an answer a question offers.
type Button struct {
	Label string          `json:"label"`
	Kind  task.ButtonKind `json:"kind"`
	Note  string          `json:"note,omitempty"`
}

// Answer is the one answer to a question.
type Answer struct {
	Button *int `json:"button,omitempty"`
	// Picks are the buttons taken of a question that takes several.
	Picks []int     `json:"picks,omitempty"`
	Words string    `json:"words,omitempty"`
	By    string    `json:"by"`
	At    time.Time `json:"at"`
}

// Notice is the latest thing a task tells one participant.
type Notice struct {
	ID     string     `json:"id"`
	Kind   string     `json:"kind"`
	By     string     `json:"by"`
	At     time.Time  `json:"at"`
	ReadAt *time.Time `json:"readAt,omitempty"`
}

// Source is what a task was last copied from: the page's version, the
// digest of what it held and the version the task took.
type Source struct {
	Page    int    `json:"page"`
	Digest  string `json:"digest"`
	Version int    `json:"version"`
}
