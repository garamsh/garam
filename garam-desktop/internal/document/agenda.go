package document

import (
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// A schedule and a to-do carry fixed fields beside the properties their
// drawer gives them (ADR-0294, ADR-0336), as an organization's do, whose
// rules this file copies from garam-server's
// platform/internal/document/agenda.go: a schedule its time, its
// attendees and the chat room it is held in, a to-do who does it, who
// answers for it, where it stands, when it is due and what the bot doing
// it ran. Every node of the type has them, so the home gathers the
// caller's own from the whole space without knowing any drawer's fields.
// One rule differs: here who a schedule or a to-do is for, and who a
// to-do keeps accountable, is a participant of the hub, named by its ID,
// where the platform names a member or a bot by its GRN.

// TodoStatus is where a to-do stands.
type TodoStatus string

// The statuses of a to-do.
const (
	TodoPlanned TodoStatus = "planned"
	TodoDoing   TodoStatus = "doing"
	TodoWaiting TodoStatus = "waiting"
	// TodoReview is a task waiting on someone (ADR-0377).
	TodoReview TodoStatus = "review"
	TodoDone   TodoStatus = "done"
)

// TodoStatuses are the statuses a to-do may have, in the order a board
// shows them.
var TodoStatuses = []TodoStatus{TodoPlanned, TodoDoing, TodoWaiting, TodoReview, TodoDone}

// RunOutcome is how a bot's run on a to-do ended.
type RunOutcome string

// The outcomes of a run.
const (
	RunDone   RunOutcome = "done"
	RunFailed RunOutcome = "failed"
)

// The limits of a schedule and a to-do; a run's note is bound by
// MaxNoteRunes, as a suggestion's is.
const (
	MaxAttendees = 50
	// MaxRuns is how many runs a to-do keeps; an older one is dropped.
	MaxRuns = 50
	// MyItems is the most schedules, and the most to-dos, a caller's
	// own answer.
	MyItems = 50
)

// Sentinel errors of a schedule and a to-do.
var (
	ErrSchedule = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.schedule",
		fmt.Sprintf("a schedule node has a start, an end not before it and at most %d attendees, each a participant once", MaxAttendees),
		map[string]string{"max": strconv.Itoa(MaxAttendees)})
	ErrRoom = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.room",
		"a schedule's room is a chat room of the same Cowork, outside the trash", nil)
	ErrTodo = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.todo",
		"a to-do node is planned, doing, waiting or done, is due on a YYYY-MM-DD date, and is assigned to a participant", nil)
	ErrAccountable = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.accountable",
		"a to-do keeps a participant accountable: a person or a bot", nil)
	ErrNotAssignee = errorx.NewWithCode(errorx.KindPermissionDenied, "cowork.not_assignee",
		"only the bot a to-do is assigned to records a run on it", nil)
	ErrRun = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.run",
		fmt.Sprintf("a run is done or failed, with a note of at most %d characters", MaxNoteRunes), nil)
)

// Schedule is what a schedule node says of itself.
type Schedule struct {
	Start time.Time  `json:"start"`
	End   *time.Time `json:"end,omitempty"`
	// Attendees are the participants it is for, by ID.
	Attendees []string `json:"attendees"`
	// Room is the ID of the chat room node it is held in, if any.
	Room string `json:"room,omitempty"`
}

// TodoRun is one run of a bot on the to-do assigned to it.
type TodoRun struct {
	Bot     string     `json:"bot"`
	At      time.Time  `json:"at"`
	Outcome RunOutcome `json:"outcome"`
	Note    string     `json:"note,omitempty"`
}

// Todo is what a to-do node says of itself.
type Todo struct {
	// Assignee is the participant doing it, by ID, if anyone.
	Assignee string `json:"assignee,omitempty"`
	// Accountable is the participant who answers for it, a person or a
	// bot, the assignee by default (ADR-0336).
	Accountable string     `json:"accountable"`
	Status      TodoStatus `json:"status"`
	// Due is a YYYY-MM-DD date, if it has one.
	Due string `json:"due,omitempty"`
	// Runs are the assignee bots' runs, the oldest first. A person's
	// write keeps them as they are.
	Runs []TodoRun `json:"runs"`
}

// named says whether who names someone a schedule or a to-do can be
// for: a participant of the hub, by its ID.
func named(who string) bool {
	return who != "" && utf8.RuneCountInString(who) <= MaxPersonRunes && text(who)
}

// IsPerson says whether who is the person of a personal space, its
// owner, rather than one of its bots.
func IsPerson(who string) bool { return who == participant.OwnerID }

// DefaultSchedule is a new schedule's when it says nothing of itself:
// from the next whole hour after now, for no one yet.
func DefaultSchedule(now time.Time) Schedule {
	return Schedule{Start: now.UTC().Truncate(time.Hour).Add(time.Hour), Attendees: []string{}}
}

// Valid checks a schedule and answers it in UTC. Whether its room is a
// chat room is the store's to check.
func (s Schedule) Valid() (Schedule, error) {
	if s.Start.IsZero() || s.End != nil && s.End.Before(s.Start) || len(s.Attendees) > MaxAttendees {
		return Schedule{}, ErrSchedule
	}
	s.Start = s.Start.UTC()
	if s.End != nil {
		end := s.End.UTC()
		s.End = &end
	}
	attendees := make([]string, 0, len(s.Attendees))
	for _, a := range s.Attendees {
		if !named(a) || slices.Contains(attendees, a) {
			return Schedule{}, ErrSchedule
		}
		attendees = append(attendees, a)
	}
	s.Attendees = attendees
	return s, nil
}

// Prepare checks a to-do editor wrote and answers it with its defaults
// filled: planned where it names no status, and accountable the
// participant it names, else its assignee, a person or a bot alike, else
// the editor (ADR-0336). runs are the runs it already has, which a write
// never changes.
func (t Todo) Prepare(editor string, runs []TodoRun) (Todo, error) {
	if t.Status == "" {
		t.Status = TodoPlanned
	}
	if !slices.Contains(TodoStatuses, t.Status) || t.Assignee != "" && !named(t.Assignee) {
		return Todo{}, ErrTodo
	}
	if t.Due != "" {
		if _, err := time.Parse(time.DateOnly, t.Due); err != nil {
			return Todo{}, ErrTodo
		}
	}
	if t.Accountable == "" {
		t.Accountable = t.Assignee
		if t.Accountable == "" {
			t.Accountable = editor
		}
	}
	if !named(t.Accountable) {
		return Todo{}, ErrAccountable
	}
	if runs == nil {
		runs = []TodoRun{}
	}
	t.Runs = runs
	return t, nil
}

// Record answers the to-do with r appended, the oldest run dropped past
// MaxRuns. Only the bot it is assigned to records one.
func (t Todo) Record(r TodoRun) (Todo, error) {
	if t.Assignee == "" || r.Bot != t.Assignee || IsPerson(r.Bot) {
		return Todo{}, ErrNotAssignee
	}
	if r.Outcome != RunDone && r.Outcome != RunFailed || utf8.RuneCountInString(r.Note) > MaxNoteRunes || !text(r.Note) {
		return Todo{}, ErrRun
	}
	r.At = r.At.UTC()
	runs := append(slices.Clone(t.Runs), r)
	t.Runs = runs[max(0, len(runs)-MaxRuns):]
	return t, nil
}

// prepareItem fills and checks a new node's schedule or to-do: one of
// its type is made where it names none, and neither is taken by a node
// of another type.
func (d *NodeDraft) prepareItem(author string, now time.Time) error {
	switch d.Type {
	case NodeSchedule:
		s := DefaultSchedule(now)
		if d.Schedule != nil {
			s = *d.Schedule
		}
		s, err := s.Valid()
		if err != nil {
			return err
		}
		d.Schedule = &s
	case NodeTodo:
		var t Todo
		if d.Todo != nil {
			t = *d.Todo
		}
		t, err := t.Prepare(author, nil)
		if err != nil {
			return err
		}
		d.Todo = &t
	}
	if d.Schedule != nil && d.Type != NodeSchedule {
		return ErrSchedule
	}
	if d.Todo != nil && d.Type != NodeTodo {
		return ErrTodo
	}
	return nil
}

// applyItem applies a change's schedule or to-do to next, and says
// whether it changed anything.
func applyItem(next *Node, editor string, c NodeChange) (bool, error) {
	changed := false
	if c.Schedule != nil {
		if next.Type != NodeSchedule {
			return false, ErrSchedule
		}
		s, err := c.Schedule.Valid()
		if err != nil {
			return false, err
		}
		if !sameJSON(s, next.Schedule) {
			next.Schedule, changed = &s, true
		}
	}
	if c.Todo != nil {
		if next.Type != NodeTodo {
			return false, ErrTodo
		}
		var runs []TodoRun
		if next.Todo != nil {
			runs = next.Todo.Runs
		}
		t, err := c.Todo.Prepare(editor, runs)
		if err != nil {
			return false, err
		}
		if !sameJSON(t, next.Todo) {
			next.Todo, changed = &t, true
		}
	}
	return changed, nil
}

// ApplyRun answers cur, a to-do, with bot's run r recorded as a new
// version by bot.
func ApplyRun(cur Node, bot string, r TodoRun) (Node, error) {
	if cur.Type != NodeTodo || cur.Todo == nil {
		return Node{}, ErrTodo
	}
	if InTrash(cur.Path) || InMemory(cur.Path) {
		return Node{}, ErrReserved
	}
	r.Bot = bot
	t, err := cur.Todo.Record(r)
	if err != nil {
		return Node{}, err
	}
	next := cur
	next.Todo = &t
	next.Editor = bot
	next.Version = cur.Version + 1
	return next, nil
}

// Person is one who can attend a schedule or be assigned a to-do: a
// person or a bot of the space, by the ID its nodes name them by.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Bot says the one is a bot, which a to-do can keep accountable
	// for too (ADR-0336).
	Bot bool `json:"bot"`
	// You says the one is the person reading.
	You bool `json:"you"`
	// Look is how garam answers a bot is drawn, nil for none.
	Look *Look `json:"look,omitempty"`
}

// Look is how a bot is drawn, as garam answers it; a part it wears none
// of is left out.
type Look struct {
	Color string `json:"color"`
	Head  string `json:"head,omitempty"`
	Face  string `json:"face,omitempty"`
	Tool  string `json:"tool,omitempty"`
}
