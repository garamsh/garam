package personaltask

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

var (
	// ErrMoved refuses a move over another than the task's last one.
	ErrMoved = errorx.NewWithCode(errorx.KindAlreadyExists, "task.moved",
		"the task has moved since the move this one names", nil)
	// ErrAnswered refuses a second answer to a question.
	ErrAnswered = errorx.NewWithCode(errorx.KindAlreadyExists, "task.answered",
		"the question has its answer", nil)
	// ErrWithdrawn refuses an answer to a question taken back.
	ErrWithdrawn = errorx.NewWithCode(errorx.KindAlreadyExists, "task.question_withdrawn",
		"the question was taken back", nil)
	// ErrUnknownQuestion refuses the ID of a question the task has none
	// of.
	ErrUnknownQuestion = errorx.NewWithCode(errorx.KindNotFound, "task.unknown",
		"there is no such question", nil)
)

// maxMoves is how many moves a task keeps, the oldest dropped first
// (ADR-0380). Its questions and answers are all kept.
const maxMoves = 200

// What a move record says happened, beside lib/task's moves.
// MovedAnswer is read by whom an answer wakes.
const (
	MovedAnswer   = "answer"
	movedWithdraw = "withdraw"
)

// The kinds of notice.
const (
	NoticeMentioned = "mentioned"
	NoticeAssigned  = "assigned"
	NoticeReview    = "review"
	NoticeDone      = "done"
)

// Gift is a new task and whom it goes to. The people it names, the
// caller has checked.
type Gift struct {
	// ID is the task's, drawn by its writer: a gift sent again under it
	// is given once.
	ID string
	// By is who gives it, To whom, and ForOwner who asked for it where
	// that is not By.
	By, To, ForOwner string
	Title, Text      string
	Due, Origin      string
	Links            []string
	Ask              *task.Question
	// Helpers work on it beside To, who is none of them.
	Helpers []string
}

// Give makes a task and gives it to someone.
func (s *Store) Give(ctx context.Context, g Gift) (Task, error) {
	to := cmp.Or(g.To, g.By)
	for _, err := range []error{
		task.CheckTitle(g.Title), task.CheckText(g.Text), task.CheckDue(g.Due),
		task.CheckLinks(g.Links), task.MoveAssign.CheckSaid("", g.Ask),
	} {
		if err != nil {
			return Task{}, err
		}
	}
	if g.Ask != nil && to == g.By {
		return Task{}, task.ErrTo
	}
	rules, err := task.New(cmp.Or(g.ForOwner, g.By), to)
	if err != nil {
		return Task{}, err
	}
	at := s.now().UTC()
	t := Task{
		ID: g.ID, Title: g.Title, Text: g.Text, Origin: g.Origin, Links: g.Links,
	}
	if g.Due != "" {
		t.Due = &Due{Start: g.Due}
	}
	for _, who := range task.Mentions(g.Text) {
		t.notice(who, NoticeMentioned, g.By, at)
	}
	if err := rules.CheckHelpers(g.Helpers); err != nil {
		return Task{}, err
	}
	t.moved(rules, Move{Move: string(task.MoveAssign), By: g.By, At: at, To: to})
	if g.Ask != nil {
		t.Moves[len(t.Moves)-1].Question = t.ask(*g.Ask, g.By, to, at)
	}
	rules.Helpers = g.Helpers
	t.help(rules, g.By, at)
	return s.Create(ctx, t)
}

// Step is one move on a task.
type Step struct {
	Move task.Move
	// Over is the ID of the task's last move as the caller saw it.
	Over string
	// Read, where not 0, is the Version the caller read the task's words
	// at: where they were written since, it is task.ErrChanged.
	Read     int
	To, Note string
	Ask      *task.Question
	// Key is the ID the move takes, one made for it where empty: a step
	// sent again under it is made once.
	Key string
}

// Move makes who's step on the task id.
func (s *Store) Move(ctx context.Context, id, who string, step Step) (Task, error) {
	if err := step.Move.CheckSaid(step.Note, step.Ask); err != nil {
		return Task{}, err
	}
	return s.Change(ctx, id, step.Read, func(t *Task) error {
		if step.Key != "" && slices.ContainsFunc(t.Moves, func(m Move) bool { return m.ID == step.Key }) {
			return errAsItStands
		}
		if step.Over != t.LastMove().ID {
			return ErrMoved
		}
		next, err := t.Rules().Apply(step.Move, who, step.To)
		if err != nil {
			return err
		}
		if step.Ask != nil && step.Move == task.MoveAssign && step.To == who {
			return task.ErrTo
		}
		at := s.now().UTC()
		m := Move{ID: step.Key, Move: string(step.Move), By: who, At: at, Note: step.Note}
		switch step.Move {
		case task.MoveAssign:
			m.To = step.To
		case task.MoveAsk, task.MoveReturn:
			m.To = next.Next
		}
		// What a helper asks goes to the assignee.
		if step.Move == task.MoveAsk && t.Rules().Helps(who) {
			m.To = t.Assignee
		}
		// A helper the task is given to leaves the helpers first, so that
		// the record says so and the assignment stays its last move.
		if step.Move == task.MoveAssign && t.Rules().Helps(step.To) {
			left := t.Rules()
			left.Helpers = slices.DeleteFunc(slices.Clone(t.Helpers), func(h string) bool { return h == step.To })
			t.help(left, who, at)
		}
		t.moved(next, m)
		// The question is added after the move, which withdraws what was
		// open before it.
		if step.Ask != nil {
			t.Moves[len(t.Moves)-1].Question = t.ask(*step.Ask, who, m.To, at)
		}
		return nil
	})
}

// SetHelpers makes helpers the helpers of the task, as who. read, where
// not 0, is the Version the caller read the task at. Whom it names, the
// caller has checked.
func (s *Store) SetHelpers(ctx context.Context, id, who string, helpers []string, read int) (Task, error) {
	return s.Change(ctx, id, read, func(t *Task) error {
		next, err := t.Rules().Rehelp(who, helpers)
		if err != nil {
			return err
		}
		if !t.help(next, who, s.now().UTC()) {
			return errAsItStands
		}
		return nil
	})
}

// help records who joins and who leaves as next has the helpers, and
// reports whether anyone did. Who is added is told.
func (t *Task) help(next task.Task, by string, at time.Time) bool {
	was := t.Helpers
	changed := false
	for _, h := range next.Helpers {
		if !slices.Contains(was, h) {
			now := t.Rules()
			now.Helpers = append(slices.Clone(t.Helpers), h)
			t.moved(now, Move{Move: string(task.MoveJoin), By: by, At: at, To: h})
			t.notice(h, NoticeAssigned, by, at)
			changed = true
		}
	}
	for _, h := range was {
		if !slices.Contains(next.Helpers, h) {
			now := t.Rules()
			now.Helpers = slices.DeleteFunc(slices.Clone(t.Helpers), func(o string) bool { return o == h })
			t.moved(now, Move{Move: string(task.MoveLeave), By: by, At: at, To: h})
			changed = true
		}
	}
	return changed
}

// Response is one answer to a question: a button by its place, or
// words.
type Response struct {
	Button *int
	Words  string
	// Over, where given, is the ID of the task's last move as the caller
	// saw it.
	Over *string
}

// Answer keeps who's answer to a question, once.
func (s *Store) Answer(ctx context.Context, id, who, question string, r Response) (Task, error) {
	return s.Change(ctx, id, 0, func(t *Task) error {
		i := t.question(question)
		if i < 0 {
			return ErrUnknownQuestion
		}
		q := &t.Questions[i]
		was := t.Rules()
		switch {
		case r.Over != nil && *r.Over != t.LastMove().ID:
			return ErrMoved
		case q.Answer != nil:
			return ErrAnswered
		case q.WithdrawnAt != nil:
			return ErrWithdrawn
		case !was.Answers(who, q.By):
			return task.ErrParty
		}
		if err := q.Question.rules().CheckAnswer(r.Button, r.Words); err != nil {
			return err
		}
		at := s.now().UTC()
		q.Answer = &Answer{Button: r.Button, Words: r.Words, By: who, At: at}
		next := was
		if !t.Asks(who) {
			var err error
			if next, err = was.Answered(who, q.By); err != nil {
				return err
			}
		}
		t.moved(next, Move{Move: MovedAnswer, By: who, At: at, Question: q.ID})
		return nil
	})
}

// Withdraw takes back a question who asked and nobody answered. One
// already withdrawn stands as it is.
func (s *Store) Withdraw(ctx context.Context, id, who, question string) (Task, error) {
	return s.Change(ctx, id, 0, func(t *Task) error {
		i := t.question(question)
		if i < 0 {
			return ErrUnknownQuestion
		}
		q := &t.Questions[i]
		switch {
		case q.By != who:
			return task.ErrParty
		case q.Answer != nil:
			return ErrAnswered
		case q.WithdrawnAt != nil:
			return errAsItStands
		}
		at := s.now().UTC()
		q.WithdrawnAt = &at
		t.moved(t.Rules().Withdrawn(who), Move{Move: movedWithdraw, By: who, At: at, Question: q.ID})
		return nil
	})
}

// PutOff keeps the task out of who's way until until, or until another
// moves it. A zero until ends that.
func (s *Store) PutOff(ctx context.Context, id, who string, until time.Time) (Task, error) {
	return s.Change(ctx, id, 0, func(t *Task) error {
		if until.IsZero() {
			delete(t.Later, who)
			return nil
		}
		if t.Later == nil {
			t.Later = map[string]time.Time{}
		}
		t.Later[who] = until.UTC()
		return nil
	})
}

// ReadNotice marks who's notice read, where it is still the one notice.
func (s *Store) ReadNotice(ctx context.Context, id, who, notice string) (Task, error) {
	return s.Change(ctx, id, 0, func(t *Task) error {
		held, ok := t.Notices[who]
		if !ok || held.ID != notice || held.ReadAt != nil {
			return errAsItStands
		}
		at := s.now().UTC()
		held.ReadAt = &at
		t.Notices[who] = held
		return nil
	})
}

// LastMove is the task's latest move, the zero Move where it has none.
func (t Task) LastMove() Move {
	if len(t.Moves) == 0 {
		return Move{}
	}
	return t.Moves[len(t.Moves)-1]
}

// Asks says whether who has an open question of the task to answer.
func (t Task) Asks(who string) bool {
	rules := t.Rules()
	return slices.ContainsFunc(t.Questions, func(q Question) bool {
		return q.WithdrawnAt == nil && q.Answer == nil && rules.Answers(who, q.By)
	})
}

func (t Task) question(id string) int {
	return slices.IndexFunc(t.Questions, func(q Question) bool { return q.ID == id })
}

// ask keeps a question of by's to to and answers its ID.
func (t *Task) ask(q task.Question, by, to string, at time.Time) string {
	asked := Asked{Text: q.Text}
	for _, b := range q.Buttons {
		asked.Buttons = append(asked.Buttons, Button(b))
	}
	id := uuid.NewString()
	t.Questions = append(t.Questions, Question{ID: id, Question: asked, By: by, To: to, At: at})
	return id
}

func (a Asked) rules() task.Question {
	out := task.Question{Text: a.Text}
	for _, b := range a.Buttons {
		out.Buttons = append(out.Buttons, task.Button(b))
	}
	return out
}

// moved records m and leaves the task as next: the open questions the
// change takes back are withdrawn, another's "later" ends, and whom the
// change calls on is told.
func (t *Task) moved(next task.Task, m Move) {
	was := t.Rules()
	t.Status, t.Assignee, t.Accountable = cmp.Or(next.Status, task.StatusPlanned), next.Assignee, next.Accountable
	t.Next, t.RequestedBy, t.Helpers = next.Next, next.RequestedBy, next.Helpers
	m.ID, m.Status = cmp.Or(m.ID, uuid.NewString()), t.Status
	// A task that was not there takes no question back.
	if was.Assignee != "" {
		for i, q := range t.Questions {
			if q.WithdrawnAt == nil && q.Answer == nil && was.Withdraws(next, q.By) {
				t.Questions[i].WithdrawnAt = &m.At
			}
		}
	}
	t.Moves = append(t.Moves, m)
	if over := len(t.Moves) - maxMoves; over > 0 {
		t.Moves = slices.Delete(t.Moves, 0, over)
	}
	for who := range t.Later {
		if who != m.By {
			delete(t.Later, who)
		}
	}
	switch {
	case t.Status != task.StatusDone:
		t.DoneAt = nil
	case was.Status != task.StatusDone:
		t.DoneAt = &m.At
	}
	if was.Assignee != t.Assignee {
		t.notice(t.Assignee, NoticeAssigned, m.By, m.At)
	}
	if t.Status == task.StatusReview && (was.Status != task.StatusReview || was.Next != t.Next) {
		t.notice(t.Next, NoticeReview, m.By, m.At)
		t.notice(t.Accountable, NoticeReview, m.By, m.At)
	}
	if t.Status == task.StatusDone && was.Status != task.StatusDone {
		t.notice(t.RequestedBy, NoticeDone, m.By, m.At)
		t.notice(t.Accountable, NoticeDone, m.By, m.At)
	}
}

// notice tells who of what by did, in place of what the task told them
// before. Nobody is told of their own change.
func (t *Task) notice(who, kind, by string, at time.Time) {
	if who == "" || who == by {
		return
	}
	if t.Notices == nil {
		t.Notices = map[string]Notice{}
	}
	t.Notices[who] = Notice{ID: uuid.NewString(), Kind: kind, By: by, At: at}
}
