// Package worktask is the tasks of both spaces as the signed-in person
// reads and moves them (ADR-0475 decision 21). Its JSON is that of
// garam's task operations, which an organization's tasks are read
// into; the personal ones are made to the same shape from the records
// of this PC.
package worktask

import (
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// ErrNotMoved refuses a task of the personal space until its tasks have
// left the pages: until then the pages are what is written.
var ErrNotMoved = errorx.NewWithCode(errorx.KindUnavailable, "cowork.tasks_moving",
	"the tasks are being moved", nil)

// Person is someone a task names.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
}

// Task is one task. Space is the organization's slug, empty for the
// personal space.
type Task struct {
	Space      string `json:"org"`
	SpaceName  string `json:"orgName"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	Text       string `json:"text,omitempty"`
	Unreadable bool   `json:"unreadable,omitempty"`
	Status     string `json:"status"`
	Stage      string `json:"stage"`
	Assignee   Person `json:"assignee"`
	// Helpers work on it beside the assignee (ADR-0521).
	Helpers []Person `json:"helpers,omitempty"`
	// MadeIn is the page it was made in, whose readers see its line.
	MadeIn string `json:"madeIn,omitempty"`
	// Mine says the person is the assignee.
	Mine        bool    `json:"mine,omitempty"`
	Accountable *Person `json:"accountable,omitempty"`
	Next        *Person `json:"next,omitempty"`
	RequestedBy Person  `json:"requestedBy"`
	Due         string  `json:"due,omitempty"`
	// Start is how a bot's start on the task stands, where one waits
	// or runs (ADR-0481).
	Start *Start `json:"start,omitempty"`
	// Origin is where the task was made from, as `chat/<message>`.
	Origin string `json:"origin,omitempty"`
	// Links are resource links, a page's as the link of its page.
	Links    []string `json:"links"`
	Comments int      `json:"comments"`
	// Questions is how many are open.
	Questions int `json:"questions"`
	// Moves are what the person may do now.
	Moves   []string `json:"moves"`
	Writes  bool     `json:"writes"`
	Deletes bool     `json:"deletes"`
	// MayErrand is `yes` where the person may have a bot of theirs do
	// the task, and Errand is there where one does.
	MayErrand string     `json:"mayErrand,omitempty"`
	Errand    *Errand    `json:"errand,omitempty"`
	Unshared  []Unshared `json:"unshared,omitempty"`
	Version   int        `json:"version"`
	Last      Move       `json:"last"`
	CreatedAt time.Time  `json:"createdAt"`
	DoneAt    *time.Time `json:"doneAt,omitempty"`
}

// Start is a bot's start on a task. State and Reason are open: a
// screen draws nothing of a state it does not know, and says of a
// reason it does not know that the task waits.
type Start struct {
	State  string     `json:"state"`
	Reason string     `json:"reason,omitempty"`
	Since  *time.Time `json:"since,omitempty"`
	Until  *time.Time `json:"until,omitempty"`
}

// Errand is a task a bot does for its assignee, with what the bot last
// asked (ADR-0398).
type Errand = document.TaskErrand

// Unshared is a linked page the assignee cannot read, told only in the
// answer to a request that gave the task or linked to it. MayShare
// says the person may share it, and Title is what they read it as.
type Unshared struct {
	Link     string `json:"link"`
	MayShare bool   `json:"mayShare"`
	Title    string `json:"title"`
}

// Move is one thing that happened to a task.
type Move struct {
	ID       string    `json:"id"`
	Move     string    `json:"move"`
	By       *Person   `json:"by,omitempty"`
	For      *Person   `json:"for,omitempty"`
	At       time.Time `json:"at"`
	Status   string    `json:"status"`
	To       *Person   `json:"to,omitempty"`
	Note     string    `json:"note,omitempty"`
	Question string    `json:"question,omitempty"`
}

// Button is an answer a question offers.
type Button struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Note  string `json:"note,omitempty"`
}

// Question is a question as it was sent and what became of it.
type Question struct {
	ID      string    `json:"id"`
	Text    string    `json:"text"`
	Buttons []Button  `json:"buttons"`
	By      Person    `json:"by"`
	At      time.Time `json:"at"`
	// Yours says it is open and the person's to answer.
	Yours bool `json:"yours"`
	// Outside says outside words are in it (ADR-0481 decision 17). A
	// garam of before sends none, which a reader takes as true.
	Outside     *bool      `json:"outside,omitempty"`
	WithdrawnAt *time.Time `json:"withdrawnAt,omitempty"`
	Answer      *Answer    `json:"answer,omitempty"`
}

// Answer is the one answer to a question.
type Answer struct {
	Button *int      `json:"button,omitempty"`
	Label  string    `json:"label,omitempty"`
	Words  string    `json:"words,omitempty"`
	By     Person    `json:"by"`
	At     time.Time `json:"at"`
}

// Comment is one comment on a task, in Markdown.
type Comment struct {
	ID       string     `json:"id"`
	By       Person     `json:"by"`
	For      *Person    `json:"for,omitempty"`
	Body     string     `json:"body"`
	At       time.Time  `json:"at"`
	EditedAt *time.Time `json:"editedAt,omitempty"`
}

// LinkPreview is what a link of a task leads to. State is `read`,
// `hidden`, `off` or `unavailable`, as garam's previews have it.
type LinkPreview struct {
	Link  string `json:"link"`
	State string `json:"state"`
	Kind  string `json:"kind,omitempty"`
	Title string `json:"title,omitempty"`
}

// Detail is a task with what happened to it, the earliest first.
type Detail struct {
	Task      Task          `json:"task"`
	Previews  []LinkPreview `json:"previews"`
	Moves     []Move        `json:"moves"`
	Questions []Question    `json:"questions"`
	Comments  []Comment     `json:"comments"`
	// MoreMoves, MoreQuestions and MoreComments say that not all of them
	// are here.
	MoreMoves     bool `json:"moreMoves"`
	MoreQuestions bool `json:"moreQuestions"`
	MoreComments  bool `json:"moreComments"`
}

// OrgRead is how reading one organization went: `read`, or `slow`,
// `unavailable` or `moving` where nothing of it is in the list. `moving`
// is an `unavailable` one whose own path says its tasks are being
// moved, and RetryAfter is then the seconds it says to wait.
type OrgRead struct {
	Org        string `json:"org"`
	Name       string `json:"name"`
	State      string `json:"state"`
	RetryAfter int    `json:"retryAfter,omitempty"`
}

// List is the open or the done tasks that name the person.
type List struct {
	Tasks []Task    `json:"tasks"`
	Orgs  []OrgRead `json:"orgs"`
	// OrgsUnread says the organizations' part could not be read, so the
	// list holds the personal tasks alone.
	OrgsUnread bool `json:"orgsUnread"`
	// Moving says the personal tasks are not in the list yet.
	Moving bool `json:"moving"`
	// More says there are tasks the list leaves out.
	More bool `json:"more"`
	// Unopened is how many personal tasks do not open or were not made
	// of their pages, so the list lacks them.
	Unopened int `json:"unopened"`
	// Locked says the keychain keeps the personal tasks shut.
	Locked bool `json:"locked"`
	// PCUnread says the personal tasks could not be read for another
	// reason.
	PCUnread bool `json:"pcUnread"`
}

// Ask is a question to send with a task or a move.
type Ask struct {
	Text    string   `json:"text"`
	Buttons []Button `json:"buttons"`
}

// Draft is a new task. The same ID sent again makes it once.
type Draft struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Text     string   `json:"text,omitempty"`
	Assignee string   `json:"assignee,omitempty"`
	Due      string   `json:"due,omitempty"`
	Links    []string `json:"links,omitempty"`
	Ask      *Ask     `json:"ask,omitempty"`
	// Origin is where the task is made from, empty where that is only
	// on this PC.
	Origin string `json:"origin,omitempty"`
	// MadeIn and Helpers are of an organization's task (ADR-0521).
	MadeIn  string   `json:"madeIn,omitempty"`
	Helpers []string `json:"helpers,omitempty"`
}

// PageLine is all that a reader of a page is told of a task made in it
// (ADR-0521).
type PageLine struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Assignee Person   `json:"assignee"`
	Helpers  []Person `json:"helpers,omitempty"`
	Due      string   `json:"due,omitempty"`
}

// MoveDraft is one move, made over the move Over names.
type MoveDraft struct {
	Move string `json:"move"`
	Over string `json:"over"`
	To   string `json:"to,omitempty"`
	Note string `json:"note,omitempty"`
	Ask  *Ask   `json:"ask,omitempty"`
}

// AnswerDraft answers a question by a button's place or in words.
type AnswerDraft struct {
	Button *int   `json:"button,omitempty"`
	Words  string `json:"words,omitempty"`
}
