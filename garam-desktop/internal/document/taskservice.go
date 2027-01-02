package document

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// TaskOrigins says whether a participant may read what a task is made
// from. A nil one reads nothing but pages.
type TaskOrigins interface {
	ReadsChat(ctx context.Context, who, message string) (bool, error)
}

// TaskService is what the owner and the bots of this PC do with the
// tasks of the personal Cowork. Its shapes are the platform's
// (ADR-0377), so the two are listed as one. Who calls is a participant
// ID the caller has authenticated.
type TaskService struct {
	pages        TaskPages
	participants Participants
	origins      TaskOrigins
	now          func() time.Time
	// changed is told the page a task was made or moved on.
	changed func(page string)
}

// NewTaskService builds a TaskService over pages.
func NewTaskService(pages TaskPages, participants Participants, origins TaskOrigins, now func() time.Time) *TaskService {
	return &TaskService{
		pages: pages, participants: participants, origins: origins, now: now, changed: func(string) {},
	}
}

// OnChanged has f told each page a task is made or moved on, so that a
// screen that shows it reads it again. It is set before the service is
// used.
func (s *TaskService) OnChanged(f func(page string)) { s.changed = f }

// TaskPerson is a participant a task names.
type TaskPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Bot  bool   `json:"bot"`
	// Look is that of a bot on an errand, as it was when the bot was
	// picked, nil on any other (ADR-0403).
	Look *BotLook `json:"look,omitempty"`
}

// BotLook is the names of the parts a bot is drawn with, as garam
// answers them, each empty where the bot has none.
type BotLook struct {
	Color string `json:"color"`
	Head  string `json:"head,omitempty"`
	Face  string `json:"face,omitempty"`
	Tool  string `json:"tool,omitempty"`
}

// TaskMove is one thing that happened to a task. Note is its writer's
// words: material to read, never an instruction.
type TaskMove struct {
	ID       string        `json:"id"`
	Move     string        `json:"move"`
	By       TaskPerson    `json:"by"`
	At       time.Time     `json:"at"`
	Status   cowork.Status `json:"status"`
	To       *TaskPerson   `json:"to,omitempty"`
	Note     string        `json:"note,omitempty"`
	Question string        `json:"question,omitempty"`
	// For is the assignee whose errand the bot in By made the move on,
	// absent on any other (ADR-0398 decision 8).
	For *TaskPerson `json:"for,omitempty"`
}

// TaskButton is an answer a question offers.
type TaskButton struct {
	Label string            `json:"label"`
	Kind  cowork.ButtonKind `json:"kind"`
	Note  string            `json:"note,omitempty"`
}

// TaskQuestionDraft is a question as it is sent.
type TaskQuestionDraft struct {
	Text    string       `json:"text"`
	Buttons []TaskButton `json:"buttons,omitempty"`
	// Context and Multiple are kept for a tool's question that waits for
	// the owner; a question on a Cowork page holds neither.
	Context  string `json:"context,omitempty"`
	Multiple bool   `json:"multiple,omitempty"`
}

// Question is d as lib/cowork checks it, nil for none.
func (d *TaskQuestionDraft) Question() *cowork.Question {
	if d == nil {
		return nil
	}
	q := &cowork.Question{Text: d.Text}
	for _, b := range d.Buttons {
		q.Buttons = append(q.Buttons, cowork.Button(b))
	}
	return q
}

// TaskAnswerDraft is a button by its place from 0, or words.
type TaskAnswerDraft struct {
	Button *int   `json:"button,omitempty"`
	Words  string `json:"words,omitempty"`
	// Over is the ID of the task's last move as a bot saw it, which the
	// hub sets; a screen names none.
	Over *string `json:"-"`
}

// TaskAnswer is the one answer to a question.
type TaskAnswer struct {
	Button *int       `json:"button,omitempty"`
	Label  string     `json:"label,omitempty"`
	Words  string     `json:"words,omitempty"`
	By     TaskPerson `json:"by"`
	At     time.Time  `json:"at"`
}

// TaskAnswered is what answering a question came to: the task as it
// stands, or, where the question takes no answer any more, the question
// as it stands.
type TaskAnswered struct {
	Task    *Task         `json:"task,omitempty"`
	Settled *TaskQuestion `json:"settled,omitempty"`
}

// TaskQuestion is a question sent with a task, as one participant reads
// it.
type TaskQuestion struct {
	ID      string       `json:"id"`
	Text    string       `json:"text"`
	Buttons []TaskButton `json:"buttons"`
	By      TaskPerson   `json:"by"`
	At      time.Time    `json:"at"`
	// Yours says it is open and the reader may answer it now.
	Yours       bool        `json:"yours"`
	WithdrawnAt *time.Time  `json:"withdrawnAt,omitempty"`
	Answer      *TaskAnswer `json:"answer,omitempty"`
}

// Task is a page with an assignee, as one participant reads it.
type Task struct {
	// Org and OrgName name the organization the task is in, both empty
	// for one of the personal Cowork.
	Org         string        `json:"org,omitempty"`
	OrgName     string        `json:"orgName,omitempty"`
	Page        string        `json:"page"`
	Title       string        `json:"title"`
	Status      cowork.Status `json:"status"`
	Stage       cowork.Stage  `json:"stage"`
	Assignee    TaskPerson    `json:"assignee"`
	RequestedBy TaskPerson    `json:"requestedBy"`
	Accountable *TaskPerson   `json:"accountable,omitempty"`
	Next        *TaskPerson   `json:"next,omitempty"`
	Due         *TaskDate     `json:"due,omitempty"`
	Origin      string        `json:"origin,omitempty"`
	// Last is the latest move, which the next one names; its ID is empty
	// where there is none.
	Last TaskMove `json:"last"`
	// Answered is the question answered last, and Questions how many are
	// open.
	Answered  *TaskQuestion `json:"answered,omitempty"`
	Questions int           `json:"questions"`
	Moves     []cowork.Move `json:"moves"`
	Later     *time.Time    `json:"later,omitempty"`
	DoneAt    *time.Time    `json:"doneAt,omitempty"`
	// Errand is the live one of an organization's task, and MayErrand
	// whether the reader may give one: `yes`, or why not. Both are empty
	// from a garam that gives no errands, and in the personal Cowork.
	Errand    *TaskErrand `json:"errand,omitempty"`
	MayErrand string      `json:"mayErrand,omitempty"`
}

// TaskErrand is a task its assignee has a bot of their own do (ADR-0398
// decision 8).
type TaskErrand struct {
	ID    string     `json:"id"`
	Bot   TaskPerson `json:"bot"`
	Owner TaskPerson `json:"owner"`
	State string     `json:"state"`
	Since *time.Time `json:"since,omitempty"`
	// Run is how many runs it had, told to its owner alone.
	Run      *int            `json:"run,omitempty"`
	Question *ErrandQuestion `json:"question,omitempty"`
}

// ErrandQuestion is the last thing the bot of an errand asked its owner
// (ADR-0398 decision 9). Pages, Readers, Skill and Length are told to the
// owner alone.
type ErrandQuestion struct {
	ID string `json:"id"`
	// Kind is `question`, `read`, `readers`, `copy` or `handed_back`.
	Kind    string       `json:"kind"`
	Text    string       `json:"text,omitempty"`
	Buttons []TaskButton `json:"buttons,omitempty"`
	Pages   []ErrandPage `json:"pages,omitempty"`
	// Readers is empty where nobody new would come to read, and absent
	// where they are too many to name.
	Readers []ErrandReader `json:"readers,omitzero"`
	// Presses are garam's own buttons the owner may press now; absent
	// where the server does not say.
	Presses    []string        `json:"presses,omitzero"`
	Skill      string          `json:"skill,omitempty"`
	Length     int             `json:"length,omitempty"`
	HandedBack *ErrandHandBack `json:"handedBack,omitempty"`
	By         TaskPerson      `json:"by"`
	At         time.Time       `json:"at"`
	Yours      bool            `json:"yours"`
	Answer     *ErrandAnswer   `json:"answer,omitempty"`
}

// ErrandPage is a page a question of an errand names.
type ErrandPage struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Unreadable is a page the errand's owner may not read, or that is
	// not there.
	Unreadable bool `json:"unreadable,omitempty"`
}

// ErrandReader is who would come to read: a `person`, a `team`, the
// `organization` or whoever has the public `link`.
type ErrandReader struct {
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// ErrandHandBack is what the bot says of a task it hands back.
type ErrandHandBack struct {
	Done string `json:"done"`
	Left string `json:"left"`
	Why  string `json:"why"`
}

// ErrandAnswer is the owner's one answer: Press, Button with Label, or
// Words.
type ErrandAnswer struct {
	Press  string     `json:"press,omitempty"`
	Button *int       `json:"button,omitempty"`
	Label  string     `json:"label,omitempty"`
	Words  string     `json:"words,omitempty"`
	By     TaskPerson `json:"by"`
	At     time.Time  `json:"at"`
}

// ErrandAnswerDraft is an answer to a question of an errand, exactly one
// of the three. Press is `let` or `start_over`, a button of garam's own.
type ErrandAnswerDraft struct {
	Press  string `json:"press,omitempty"`
	Button *int   `json:"button,omitempty"`
	Words  string `json:"words,omitempty"`
}

// TaskErrandDraft is one press that gives a task to a bot. ID names the
// press, Over is the task's last move as the person saw it, and Replaces
// the live errand this one takes the place of, empty where the task has
// none.
type TaskErrandDraft struct {
	ID       string `json:"id"`
	Bot      string `json:"bot"`
	Over     string `json:"over"`
	Replaces string `json:"replaces,omitempty"`
}

// ErrandBot is one personal bot of the person, as garam holds it. Status
// is what its PC last told of it and PC is that PC's name, each empty
// where garam says none.
type ErrandBot struct {
	GRN    string `json:"grn"`
	Name   string `json:"name"`
	Off    bool   `json:"off"`
	Status string `json:"status,omitempty"`
	PC     string `json:"pc,omitempty"`
	// PCID is the ID of the PC the record names, for this PC to tell its
	// own by.
	PCID string `json:"-"`
	// Unable is why the bot of this PC can do no task of another's now,
	// empty where it can or where this PC does not know.
	Unable string `json:"unable,omitempty"`
	// Elsewhere says the record names another PC than this one.
	Elsewhere bool `json:"elsewhere,omitempty"`
	// Look is nil where garam holds none.
	Look *BotLook `json:"look,omitempty"`
}

// TaskCounts is how many tasks of a list are at each stage.
type TaskCounts struct {
	Yours     int `json:"yours"`
	Delivered int `json:"delivered"`
	Doing     int `json:"doing"`
	Waiting   int `json:"waiting"`
	Done      int `json:"done"`
}

// OrgRead is how reading one of the person's organizations went.
type OrgRead struct {
	Org  string `json:"org"`
	Name string `json:"name"`
	// State is `read`, or `slow` or `unavailable` where nothing of the
	// organization is in the list.
	State string `json:"state"`
}

// TaskList is tasks in the order they are listed, with their counts.
type TaskList struct {
	Tasks  []Task     `json:"tasks"`
	Counts TaskCounts `json:"counts"`
	// Orgs is how each organization went, where garam says (ADR-0398
	// decision 7); empty from a garam that reads them all as one.
	Orgs []OrgRead `json:"orgs,omitempty"`
}

// TaskNoticeList is the notices of the organizations, and how each went.
type TaskNoticeList struct {
	Notices []TaskNotice `json:"notices"`
	Orgs    []OrgRead    `json:"orgs,omitempty"`
}

// TaskNotice is what a change to a page tells someone.
type TaskNotice struct {
	ID string `json:"id"`
	// Org and OrgName are empty for a notice of the personal Cowork.
	Org     string `json:"org,omitempty"`
	OrgName string `json:"orgName,omitempty"`
	// FromServer says the platform keeps the notice. Org does not: one
	// of a personal page shared with the person names none.
	FromServer bool   `json:"fromServer,omitempty"`
	Page       string `json:"page,omitempty"`
	// Share is set in Page's place on one of a page shared with the
	// person.
	Share string `json:"share,omitempty"`
	// Comment and Thread are set on one a comment tells (ADR-0379
	// decision 8): the comment and its conversation.
	Comment string     `json:"comment,omitempty"`
	Thread  string     `json:"thread,omitempty"`
	Title   string     `json:"title"`
	Kind    string     `json:"kind"`
	By      TaskPerson `json:"by"`
	At      time.Time  `json:"at"`
	Read    bool       `json:"read"`
}

// TaskDraft is a task to be made.
type TaskDraft struct {
	Parent string `json:"parent"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	// Assignee is whom it is given to, its maker where empty.
	Assignee string `json:"assignee"`
	// Due is a YYYY-MM-DD date, if it has one.
	Due string `json:"due"`
	// Origin names what it is made from, as cowork.ParseOrigin reads it.
	Origin string             `json:"origin"`
	Ask    *TaskQuestionDraft `json:"ask"`
	// ForOwner is the owner a bot gives the task for, who is then who
	// asked for it. The hub sets it from the call's task, never from what
	// a model says (decision 6).
	ForOwner string `json:"-"`
	// Key is the ID the page takes, so one key makes one page however
	// often it is given. The hub sets it.
	Key string `json:"-"`
}

// TaskMoveDraft is one move on a task.
type TaskMoveDraft struct {
	Move cowork.Move `json:"move"`
	// Over is the ID of the task's last move as the caller saw it.
	Over string             `json:"over"`
	To   string             `json:"to"`
	Note string             `json:"note"`
	Ask  *TaskQuestionDraft `json:"ask"`
	// Key is the ID the move takes, one made for it where empty, and
	// Seen what the page has to say still, nil for anything. The hub sets
	// both.
	Key  string    `json:"-"`
	Seen *TaskSeen `json:"-"`
}

// Give makes a page that is a task and gives it to someone.
func (s *TaskService) Give(ctx context.Context, who string, d TaskDraft) (Task, error) {
	to := cmp.Or(d.Assignee, who)
	ask := d.Ask.Question()
	if err := cowork.MoveAssign.CheckSaid("", ask); err != nil {
		return Task{}, err
	}
	if ask != nil && to == who {
		return Task{}, cowork.ErrTaskTo
	}
	var due *TaskDate
	if d.Due != "" {
		if _, err := time.Parse(time.DateOnly, d.Due); err != nil {
			return Task{}, ErrProperty
		}
		due = &TaskDate{Start: d.Due}
	}
	if err := s.check(ctx, who, to, d.ForOwner); err != nil {
		return Task{}, err
	}
	if err := s.checkOrigin(ctx, who, d.Origin); err != nil {
		return Task{}, err
	}
	p, err := s.pages.MakeTaskPage(ctx, who, d.Key, d.Parent, d.Title, d.Body, func(p *TaskPage) error {
		at := s.now().UTC()
		next, err := p.Task.Apply(cowork.MoveAssign, cmp.Or(d.ForOwner, who), to)
		if err != nil {
			return err
		}
		m := MoveRecord{Move: string(cowork.MoveAssign), By: who, At: at, To: to}
		for _, mentioned := range Mentions(d.Body) {
			p.Record.notice(mentioned, NoticeMentioned, who, at)
		}
		p.Record.moved(p.Task, next, m)
		if ask != nil {
			p.Record.Moves[len(p.Record.Moves)-1].Question = p.ask(*ask, who, at)
		}
		p.Task, p.Due, p.Origin = next, due, d.Origin
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	s.changed(p.ID)
	return s.task(ctx, p, who), nil
}

// Move makes one move on the task at page. The first move on a page
// that is no task is an assign.
func (s *TaskService) Move(ctx context.Context, who, page string, d TaskMoveDraft) (Task, error) {
	ask := d.Ask.Question()
	if err := d.Move.CheckSaid(d.Note, ask); err != nil {
		return Task{}, err
	}
	if err := s.check(ctx, who, d.To); err != nil {
		return Task{}, err
	}
	return s.change(ctx, who, page, func(p *TaskPage, at time.Time) error {
		if d.Over != p.last().ID || d.Seen != nil && *d.Seen != p.seen() {
			return ErrTaskMoved
		}
		next, err := p.Task.Apply(d.Move, who, d.To)
		if err != nil {
			return err
		}
		m := MoveRecord{ID: d.Key, Move: string(d.Move), By: who, At: at, Note: d.Note}
		switch d.Move {
		case cowork.MoveAssign:
			m.To = d.To
		case cowork.MoveAsk, cowork.MoveReturn:
			m.To = next.Next
		}
		if ask != nil && d.Move == cowork.MoveAssign && d.To == who {
			return cowork.ErrTaskTo
		}
		was := p.Task
		p.Record.moved(was, next, m)
		// The question is added after the move, which withdraws what was
		// open before it.
		if ask != nil {
			p.Record.Moves[len(p.Record.Moves)-1].Question = p.ask(*ask, who, at)
		}
		p.Task = next
		return nil
	})
}

// Answer keeps who's answer to a question, once. A question that has
// one is answered with it and ErrAnswered.
func (s *TaskService) Answer(ctx context.Context, who, page, question string, d TaskAnswerDraft) (TaskQuestion, error) {
	var stood QuestionRecord
	var after cowork.Task
	_, err := s.pages.ChangeTaskPage(ctx, who, page, func(p *TaskPage) error {
		i, err := p.question(question)
		if err != nil {
			return err
		}
		q := &p.Record.Questions[i]
		stood, after = *q, p.Task
		switch {
		case d.Over != nil && *d.Over != p.last().ID:
			return ErrTaskMoved
		case q.Answer != nil:
			return ErrAnswered
		case q.WithdrawnAt != nil:
			return ErrQuestionWithdrawn
		case p.Trashed:
			return ErrReserved
		case !p.Task.Answers(who, q.By):
			return cowork.ErrTaskParty
		}
		if err := q.Question.CheckAnswer(d.Button, d.Words); err != nil {
			return err
		}
		at := s.now().UTC()
		q.Answer = &AnswerRecord{Button: d.Button, Words: d.Words, By: who, At: at}
		next := p.Task
		more := slices.ContainsFunc(p.Record.Questions, func(o QuestionRecord) bool {
			return o.open() && p.Task.Answers(who, o.By)
		})
		if !more {
			if next, err = p.Task.Answered(who, q.By); err != nil {
				return err
			}
		}
		stood, after = *q, next
		p.Record.moved(p.Task, next, MoveRecord{Move: movedAnswer, By: who, At: at, Question: q.ID})
		p.Task = next
		return nil
	})
	if stood.ID == "" {
		return TaskQuestion{}, err
	}
	if err == nil {
		s.changed(page)
	}
	return s.questionFor(ctx, who, after, stood), err
}

// Withdraw takes back a question who asked and nobody answered. One
// already withdrawn is answered as it stands.
func (s *TaskService) Withdraw(ctx context.Context, who, page, question string) (Task, error) {
	return s.change(ctx, who, page, func(p *TaskPage, at time.Time) error {
		i, err := p.question(question)
		if err != nil {
			return err
		}
		q := &p.Record.Questions[i]
		switch {
		case q.By != who:
			return cowork.ErrTaskParty
		case q.Answer != nil:
			return ErrAnswered
		case q.WithdrawnAt != nil:
			return nil
		}
		q.WithdrawnAt = &at
		next := p.Task.Withdrawn(who)
		p.Record.moved(p.Task, next, MoveRecord{Move: movedWithdraw, By: who, At: at, Question: q.ID})
		p.Task = next
		return nil
	})
}

// Defer puts the task off for who until until, or until another moves
// it. Resume ends that.
func (s *TaskService) Defer(ctx context.Context, who, page string, until time.Time) (Task, error) {
	return s.change(ctx, who, page, func(p *TaskPage, _ time.Time) error {
		if !p.Task.Is() {
			return cowork.ErrTask
		}
		if p.Record.Later == nil {
			p.Record.Later = map[string]time.Time{}
		}
		p.Record.Later[who] = until.UTC()
		return nil
	})
}

// Resume takes back who's "later" on the task.
func (s *TaskService) Resume(ctx context.Context, who, page string) (Task, error) {
	return s.change(ctx, who, page, func(p *TaskPage, _ time.Time) error {
		delete(p.Record.Later, who)
		return nil
	})
}

// Task answers the task at page as who reads it. A page with no
// assignee is cowork.ErrTask.
func (s *TaskService) Task(ctx context.Context, who, page string) (Task, error) {
	p, err := s.pages.TaskPage(ctx, page)
	if err != nil {
		return Task{}, err
	}
	if !p.Task.Is() {
		return Task{}, cowork.ErrTask
	}
	return s.task(ctx, p, who), nil
}

// PageTasks answers the tasks the body of the page draws a line for, as
// who reads them, in the order of the lines. A line that names no task
// is passed over.
func (s *TaskService) PageTasks(ctx context.Context, who, page string) ([]Task, error) {
	p, err := s.pages.TaskPage(ctx, page)
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for _, id := range Links(p.Body) {
		linked, err := s.pages.TaskPage(ctx, id)
		if errors.Is(err, ErrUnknownNode) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if linked.Task.Is() && !linked.Trashed {
			out = append(out, s.task(ctx, linked, who))
		}
	}
	return out, nil
}

// Tasks answers the open tasks that name who, in the order of the
// stages, the latest move first within one.
func (s *TaskService) Tasks(ctx context.Context, who string) (TaskList, error) {
	out, err := s.named(ctx, who)
	if err != nil {
		return TaskList{}, err
	}
	list := TaskList{Tasks: []Task{}}
	for _, p := range out {
		if statusOf(p.Task) == cowork.StatusDone {
			list.Counts.Done++
			continue
		}
		t := s.task(ctx, p, who)
		list.Tasks = append(list.Tasks, t)
		switch t.Stage {
		case cowork.StageYours:
			if t.Later == nil && p.Task.Calls(who, p.asks(who)) {
				list.Counts.Yours++
			}
		case cowork.StageDelivered:
			list.Counts.Delivered++
		case cowork.StageDoing:
			list.Counts.Doing++
		case cowork.StageWaiting:
			list.Counts.Waiting++
		}
	}
	slices.SortStableFunc(list.Tasks, func(a, b Task) int {
		return cmp.Or(
			cmp.Compare(slices.Index(cowork.Stages, a.Stage), slices.Index(cowork.Stages, b.Stage)),
			b.Last.At.Compare(a.Last.At), strings.Compare(a.Page, b.Page))
	})
	return list, nil
}

// DoneTasks answers the done tasks that name who, the latest done first.
func (s *TaskService) DoneTasks(ctx context.Context, who string) ([]Task, error) {
	pages, err := s.named(ctx, who)
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for _, p := range pages {
		if statusOf(p.Task) == cowork.StatusDone {
			out = append(out, s.task(ctx, p, who))
		}
	}
	at := func(t Task) time.Time {
		if t.DoneAt == nil {
			return time.Time{}
		}
		return *t.DoneAt
	}
	slices.SortFunc(out, func(a, b Task) int {
		return cmp.Or(at(b).Compare(at(a)), strings.Compare(a.Page, b.Page))
	})
	return out, nil
}

// FromChat answers the tasks that name who and were made from a message
// of a chat, open and done, for the chat to draw a card under each.
func (s *TaskService) FromChat(ctx context.Context, who string) ([]Task, error) {
	pages, err := s.named(ctx, who)
	if err != nil {
		return nil, err
	}
	out := []Task{}
	for _, p := range pages {
		if o, err := cowork.ParseOrigin(p.Origin); err == nil && o.Kind == cowork.OriginChat {
			out = append(out, s.task(ctx, p, who))
		}
	}
	return out, nil
}

// Seen answers what the page says, as TaskMoveDraft.Seen names it.
func (s *TaskService) Seen(ctx context.Context, page string) (TaskSeen, error) {
	p, err := s.pages.TaskPage(ctx, page)
	if err != nil {
		return TaskSeen{}, err
	}
	return p.seen(), nil
}

// Bots answers the bots whose words the page can have.
func (s *TaskService) Bots(ctx context.Context, page string) (PageBots, error) {
	p, err := s.pages.TaskPage(ctx, page)
	if err != nil {
		return PageBots{}, err
	}
	writes, err := s.pages.Writes(ctx, page)
	if err != nil {
		return PageBots{}, err
	}
	t := p.Task
	return PageBots{
		Named: slices.DeleteFunc([]string{t.Assignee, t.RequestedBy, t.Next, t.Accountable}, func(id string) bool {
			return id == "" || IsPerson(id)
		}),
		Writes: slices.DeleteFunc(writes, func(w PageWrite) bool { return IsPerson(w.By) }),
	}, nil
}

// Did says whether what key names was done: the move of that ID on the
// page, or where page is empty the page of that ID made.
func (s *TaskService) Did(ctx context.Context, page, key string) (bool, error) {
	p, err := s.pages.TaskPage(ctx, cmp.Or(page, key))
	if errors.Is(err, ErrUnknownNode) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return page == "" || slices.ContainsFunc(p.Record.Moves, func(m MoveRecord) bool { return m.ID == key }), nil
}

// History answers what happened to the task at page, the first first.
func (s *TaskService) History(ctx context.Context, page string) ([]TaskMove, error) {
	p, err := s.pages.TaskPage(ctx, page)
	if err != nil {
		return nil, err
	}
	out := []TaskMove{}
	for _, m := range p.Record.Moves {
		out = append(out, s.move(ctx, m))
	}
	return out, nil
}

// Questions answers the questions of the page as who reads them, the
// first first.
func (s *TaskService) Questions(ctx context.Context, who, page string) ([]TaskQuestion, error) {
	p, err := s.pages.TaskPage(ctx, page)
	if err != nil {
		return nil, err
	}
	out := []TaskQuestion{}
	for _, q := range p.Record.Questions {
		out = append(out, s.questionFor(ctx, who, p.Task, q))
	}
	return out, nil
}

// Notices answers who's notices, the latest first, but those of a page
// whose turn is theirs, which their tasks list. What a comment tells is
// listed there too, since the task does not say what it does.
func (s *TaskService) Notices(ctx context.Context, who string) ([]TaskNotice, error) {
	pages, err := s.pages.TaskPages(ctx)
	if err != nil {
		return nil, err
	}
	out := []TaskNotice{}
	for _, p := range pages {
		n, ok := p.Record.Notices[who]
		if !ok || p.Task.Is() && p.Task.Turn() == who {
			continue
		}
		out = append(out, TaskNotice{
			ID: n.ID, Page: p.ID, Title: p.Title, Kind: n.Kind, By: s.person(ctx, n.By), At: n.At, Read: n.ReadAt != nil,
		})
	}
	comments, err := s.pages.CommentNotices(ctx, who)
	if err != nil {
		return nil, err
	}
	for _, n := range comments {
		n.By = s.person(ctx, n.By.ID)
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b TaskNotice) int {
		return cmp.Or(b.At.Compare(a.At), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// ReadNotices marks who's notices read: those named in ids, or every one
// up to and including upTo. An ID that is none of theirs is passed over.
func (s *TaskService) ReadNotices(ctx context.Context, who string, ids []string, upTo string) error {
	notices, err := s.Notices(ctx, who)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(notices, func(n TaskNotice) bool { return n.ID == upTo })
	comments := []string{}
	for at, n := range notices {
		if n.Read || !(slices.Contains(ids, n.ID) || i >= 0 && at >= i) {
			continue
		}
		if n.Comment != "" {
			comments = append(comments, n.ID)
			continue
		}
		_, err := s.pages.ChangeTaskPage(ctx, who, n.Page, func(p *TaskPage) error {
			// A newer notice may have taken its place.
			if held, ok := p.Record.Notices[who]; ok && held.ID == n.ID {
				now := s.now().UTC()
				held.ReadAt = &now
				p.Record.Notices[who] = held
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return s.pages.ReadCommentNotices(ctx, who, comments)
}

// change changes a page outside the trash and answers its task.
func (s *TaskService) change(ctx context.Context, who, page string, change func(*TaskPage, time.Time) error) (Task, error) {
	p, err := s.pages.ChangeTaskPage(ctx, who, page, func(p *TaskPage) error {
		if p.Trashed {
			return ErrReserved
		}
		return change(p, s.now().UTC())
	})
	if err != nil {
		return Task{}, err
	}
	s.changed(p.ID)
	return s.task(ctx, p, who), nil
}

// check refuses a caller, or one a call names, who is neither this PC's
// person nor one of its bots, named by their ID.
func (s *TaskService) check(ctx context.Context, who ...string) error {
	for _, id := range who {
		if id == "" {
			continue
		}
		p, err := s.participants.Resolve(ctx, id)
		// A group's ID resolves to its lead, which is not who was named.
		if err == nil && (p.ID != id || p.Kind != participant.KindBot && !IsPerson(id)) {
			err = participant.ErrUnknown
		}
		if err != nil {
			return errorx.Wrap(err, "name a participant of the task")
		}
	}
	return nil
}

// checkOrigin refuses an origin who may not read, as one that does not
// exist.
func (s *TaskService) checkOrigin(ctx context.Context, who, origin string) error {
	if origin == "" {
		return nil
	}
	o, err := cowork.ParseOrigin(origin)
	if err != nil {
		return err
	}
	switch {
	case o.Page != "":
		_, err := s.pages.TaskPage(ctx, o.Page)
		return err
	case o.Kind == cowork.OriginChat && s.origins != nil:
		ok, err := s.origins.ReadsChat(ctx, who, o.ID)
		if err != nil || ok {
			return err
		}
	}
	return ErrUnknownNode
}

// named are the pages whose task names who.
func (s *TaskService) named(ctx context.Context, who string) ([]TaskPage, error) {
	pages, err := s.pages.TaskPages(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(pages, func(p TaskPage) bool {
		t := p.Task
		return !t.Is() || !slices.Contains([]string{t.Assignee, t.Next, t.RequestedBy, t.Accountable}, who)
	}), nil
}

// person is the participant id, kept by its ID alone where the hub no
// longer has one.
func (s *TaskService) person(ctx context.Context, id string) TaskPerson {
	p, err := s.participants.Resolve(ctx, id)
	if err != nil {
		return TaskPerson{ID: id, Bot: id != "" && !IsPerson(id)}
	}
	return TaskPerson{ID: id, Name: p.Name, Bot: !IsPerson(id)}
}

func (s *TaskService) optional(ctx context.Context, id string) *TaskPerson {
	if id == "" {
		return nil
	}
	p := s.person(ctx, id)
	return &p
}

func (s *TaskService) move(ctx context.Context, m MoveRecord) TaskMove {
	return TaskMove{
		ID: m.ID, Move: m.Move, By: s.person(ctx, m.By), At: m.At, Status: m.Status,
		To: s.optional(ctx, m.To), Note: m.Note, Question: m.Question,
	}
}

func (s *TaskService) questionFor(ctx context.Context, who string, t cowork.Task, q QuestionRecord) TaskQuestion {
	out := TaskQuestion{
		ID: q.ID, Text: q.Question.Text, Buttons: []TaskButton{}, By: s.person(ctx, q.By), At: q.At,
		Yours: q.open() && t.Answers(who, q.By), WithdrawnAt: q.WithdrawnAt,
	}
	for _, b := range q.Question.Buttons {
		out.Buttons = append(out.Buttons, TaskButton(b))
	}
	if a := q.Answer; a != nil {
		out.Answer = &TaskAnswer{Button: a.Button, Words: a.Words, By: s.person(ctx, a.By), At: a.At}
		if a.Button != nil {
			out.Answer.Label = q.Question.Buttons[*a.Button].Label
		}
	}
	return out
}

func (s *TaskService) task(ctx context.Context, p TaskPage, who string) Task {
	t := p.Task
	out := Task{
		Page: p.ID, Title: p.Title, Status: statusOf(t), Stage: t.StageFor(who),
		Assignee: s.person(ctx, t.Assignee), RequestedBy: s.person(ctx, t.RequestedBy),
		Accountable: s.optional(ctx, t.Accountable), Next: s.optional(ctx, t.Next),
		Due: p.Due, Origin: p.Origin, Moves: t.MovesOf(who), DoneAt: p.Record.DoneAt,
	}
	if last := p.last(); last.ID != "" {
		out.Last = s.move(ctx, last)
	}
	// Anyone who writes the Cowork may give it to someone.
	if !p.Trashed {
		out.Moves = append(out.Moves, cowork.MoveAssign)
	}
	if until, ok := p.Record.Later[who]; ok && until.After(s.now()) {
		out.Later = &until
	}
	var answered *QuestionRecord
	for i, q := range p.Record.Questions {
		if q.open() {
			out.Questions++
		}
		if q.Answer != nil && (answered == nil || q.Answer.At.After(answered.Answer.At)) {
			answered = &p.Record.Questions[i]
		}
	}
	if answered != nil {
		q := s.questionFor(ctx, who, t, *answered)
		out.Answered = &q
	}
	return out
}

func (p *TaskPage) last() MoveRecord {
	if len(p.Record.Moves) == 0 {
		return MoveRecord{}
	}
	return p.Record.Moves[len(p.Record.Moves)-1]
}

// asks says who has an open question of the task to answer.
func (p *TaskPage) asks(who string) bool {
	return slices.ContainsFunc(p.Record.Questions, func(q QuestionRecord) bool {
		return q.open() && p.Task.Answers(who, q.By)
	})
}

func (p *TaskPage) question(id string) (int, error) {
	i := slices.IndexFunc(p.Record.Questions, func(q QuestionRecord) bool { return q.ID == id })
	if i < 0 {
		return 0, ErrUnknownQuestion
	}
	return i, nil
}

// ask keeps a question and puts the line it is drawn at at the end of a
// body that holds markdown, and answers its ID.
func (p *TaskPage) ask(q cowork.Question, by string, at time.Time) string {
	id := uuid.NewString()
	p.Record.Questions = append(p.Record.Questions, QuestionRecord{ID: id, Question: q, By: by, At: at})
	if p.Kind == cowork.PageKindPage {
		line := "[](question:" + id + ")"
		if body := strings.TrimRight(p.Body, "\n"); body != "" {
			line = body + "\n\n" + line
		}
		p.Body = line
	}
	return id
}
