package worktask

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// me is who the person is in their own space.
const me = participant.OwnerID

// Personal is the personal tasks as their owner reads and moves them:
// records beside the pages (ADR-0475 decision 19).
type Personal struct {
	Store *personaltask.Store
	// People names whom a task names.
	People document.Participants
	Pages  Pages
}

// List answers the open tasks that name the owner, in the order of
// their stages with the latest move first within one, or the done ones,
// the latest done first. unopened are the IDs of the tasks whose record
// does not open.
func (p Personal) List(ctx context.Context, done bool) (tasks []Task, unopened []string, err error) {
	all, unopened, err := p.Store.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	all = slices.DeleteFunc(all, func(t personaltask.Task) bool {
		return !slices.Contains(t.Rules().Parties(), me) || (t.Status == task.StatusDone) != done
	})
	out := make([]Task, 0, len(all))
	for _, t := range all {
		out = append(out, p.task(ctx, t))
	}
	Sort(out, done)
	return out, unopened, nil
}

// Sort puts tasks in the order they are listed: open ones by stage and
// then the latest move, done ones the latest done first.
func Sort(tasks []Task, done bool) {
	slices.SortStableFunc(tasks, func(a, b Task) int {
		if done {
			if a.DoneAt != nil && b.DoneAt != nil {
				return b.DoneAt.Compare(*a.DoneAt)
			}
			return b.Last.At.Compare(a.Last.At)
		}
		stage := func(t Task) int { return slices.Index(task.Stages, task.Stage(t.Stage)) }
		if order := stage(a) - stage(b); order != 0 {
			return order
		}
		if order := b.Last.At.Compare(a.Last.At); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
}

// Task answers the task id with what happened to it. The owner reads
// every task of their space.
func (p Personal) Task(ctx context.Context, id string) (Detail, error) {
	t, err := p.Store.Get(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	out := Detail{
		Task: p.task(ctx, t), Previews: []LinkPreview{}, Moves: []Move{},
		Questions: []Question{}, Comments: []Comment{},
		// A task that keeps as many moves as it may has dropped earlier
		// ones.
		MoreMoves: len(t.Moves) >= document.MaxTaskMoves,
	}
	for _, m := range t.Moves {
		out.Moves = append(out.Moves, p.move(ctx, m))
	}
	rules := t.Rules()
	for _, q := range t.Questions {
		out.Questions = append(out.Questions, p.question(ctx, rules, q))
	}
	for _, c := range t.Comments {
		out.Comments = append(out.Comments, Comment{
			ID: c.ID, By: p.person(ctx, c.By), Body: c.Body, At: c.At, EditedAt: c.EditedAt,
		})
	}
	for _, l := range t.Links {
		out.Previews = append(out.Previews, p.preview(ctx, l))
	}
	return out, nil
}

// Create makes the task d and gives it to whom it names, the owner
// where it names nobody.
func (p Personal) Create(ctx context.Context, d Draft) (Task, error) {
	if err := p.check(ctx, d.Assignee); err != nil {
		return Task{}, err
	}
	t, err := p.Store.Give(ctx, personaltask.Gift{
		ID: d.ID, By: me, To: d.Assignee, Title: d.Title, Text: d.Text, Due: d.Due,
		Origin: d.Origin, Links: d.Links, Ask: question(d.Ask),
	})
	if err != nil {
		return Task{}, err
	}
	if !sentAs(t, d) {
		return Task{}, personaltask.ErrIDUsed
	}
	return p.task(ctx, t), nil
}

// sentAs says whether t is what d asks for. A store answers the task it
// has under the ID, so a draft changed since it was first sent would be
// dropped without a word.
func sentAs(t personaltask.Task, d Draft) bool {
	due := ""
	if t.Due != nil {
		due = t.Due.Start
	}
	// A task that keeps as many moves as it may has dropped its first.
	given := len(t.Moves) >= document.MaxTaskMoves || len(t.Moves) > 0 && t.Moves[0].To == cmp.Or(d.Assignee, me)
	asked := d.Ask == nil || slices.ContainsFunc(t.Questions, func(q personaltask.Question) bool {
		return q.By == me && q.Question.Text == d.Ask.Text
	})
	return t.Title == d.Title && t.Text == d.Text && due == d.Due && t.Origin == d.Origin &&
		slices.Equal(t.Links, d.Links) && given && asked
}

// Move makes one move of the owner's on the task id.
func (p Personal) Move(ctx context.Context, id string, d MoveDraft) (Task, error) {
	if err := p.check(ctx, d.To); err != nil {
		return Task{}, err
	}
	t, err := p.Store.Move(ctx, id, me, personaltask.Step{
		Move: task.Move(d.Move), Over: d.Over, To: d.To, Note: d.Note, Ask: question(d.Ask),
	})
	if err != nil {
		return Task{}, err
	}
	return p.task(ctx, t), nil
}

// SetDue sets the day the task id is due, over the version of it the
// owner read. An empty due takes it off.
func (p Personal) SetDue(ctx context.Context, id, due string, version int) (Task, error) {
	return p.write(ctx, id, version, func(t *personaltask.Task) error {
		t.Due = nil
		if due != "" {
			t.Due = &personaltask.Due{Start: due}
		}
		return nil
	})
}

// Change rewrites the title or the text of the task id, over the version
// of it the owner read. A nil one stays.
func (p Personal) Change(ctx context.Context, id string, title, text *string, version int) (Task, error) {
	return p.write(ctx, id, version, func(t *personaltask.Task) error {
		if title != nil {
			if err := task.CheckTitle(*title); err != nil {
				return err
			}
			t.Title = *title
		}
		if text != nil {
			if err := task.CheckText(*text); err != nil {
				return err
			}
			t.Text = *text
		}
		return nil
	})
}

// Unlink takes link off the task id. One the task does not have leaves
// it as it is.
func (p Personal) Unlink(ctx context.Context, id, link string, version int) (Task, error) {
	return p.write(ctx, id, version, func(t *personaltask.Task) error {
		t.Links = slices.DeleteFunc(t.Links, func(l string) bool { return l == link })
		return nil
	})
}

// write changes what only those who may give the task on change.
func (p Personal) write(
	ctx context.Context, id string, version int, change func(*personaltask.Task) error,
) (Task, error) {
	t, err := p.Store.Change(ctx, id, version, func(t *personaltask.Task) error {
		if !t.Rules().Writes(me) {
			return task.ErrParty
		}
		return change(t)
	})
	if err != nil {
		return Task{}, err
	}
	return p.task(ctx, t), nil
}

// EditComment changes a comment of the owner's on the task id.
func (p Personal) EditComment(ctx context.Context, id, comment, body string) error {
	_, err := p.Store.EditComment(ctx, id, me, comment, body)
	return err
}

// DeleteComment removes a comment from the task id.
func (p Personal) DeleteComment(ctx context.Context, id, comment string) error {
	_, err := p.Store.DeleteComment(ctx, id, me, comment)
	return err
}

// Answer keeps the owner's answer to a question of the task id.
func (p Personal) Answer(ctx context.Context, id, question string, d AnswerDraft) (Task, error) {
	t, err := p.Store.Answer(ctx, id, me, question, personaltask.Response{Button: d.Button, Picks: d.Picks, Words: d.Words})
	if err != nil {
		return Task{}, err
	}
	return p.task(ctx, t), nil
}

// Withdraw takes back a question the owner asked.
func (p Personal) Withdraw(ctx context.Context, id, question string) (Task, error) {
	t, err := p.Store.Withdraw(ctx, id, me, question)
	if err != nil {
		return Task{}, err
	}
	return p.task(ctx, t), nil
}

// Comment writes the owner's comment on the task id. The same comment
// ID sent again writes it once.
func (p Personal) Comment(ctx context.Context, id, comment, body string) error {
	t, err := p.Store.Comment(ctx, id, me, comment, body)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(t.Comments, func(c personaltask.Comment) bool {
		return c.ID == comment && c.EditedAt == nil && c.Body != body
	}) {
		return personaltask.ErrIDUsed
	}
	return nil
}

// Delete removes the task id for good.
func (p Personal) Delete(ctx context.Context, id string) error {
	t, err := p.Store.Get(ctx, id)
	if err != nil {
		return err
	}
	if !t.Rules().Deletes(me) {
		return task.ErrParty
	}
	return p.Store.Delete(ctx, id)
}

// check refuses one who is neither the owner nor a bot of this PC,
// named by their ID.
func (p Personal) check(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	found, err := p.People.Resolve(ctx, id)
	// A group's ID resolves to its lead, which is not who was named.
	if err == nil && (found.ID != id || found.Kind != participant.KindBot && !document.IsPerson(id)) {
		err = participant.ErrUnknown
	}
	if err != nil {
		return errorx.Wrap(err, "name a participant of the task")
	}
	return nil
}

// person is the participant id, kept by its ID alone where the hub no
// longer has one.
func (p Personal) person(ctx context.Context, id string) Person {
	out := Person{ID: id, Bot: id != "" && !document.IsPerson(id)}
	if found, err := p.People.Resolve(ctx, id); err == nil {
		out.Name = found.Name
	}
	return out
}

func (p Personal) optional(ctx context.Context, id string) *Person {
	if id == "" {
		return nil
	}
	out := p.person(ctx, id)
	return &out
}

func (p Personal) move(ctx context.Context, m personaltask.Move) Move {
	return Move{
		ID: m.ID, Move: m.Move, By: p.optional(ctx, m.By), At: m.At, Status: string(m.Status),
		To: p.optional(ctx, m.To), Note: m.Note, Question: m.Question,
	}
}

func (p Personal) question(ctx context.Context, rules task.Task, q personaltask.Question) Question {
	out := Question{
		ID: q.ID, Text: q.Question.Text, Buttons: []Button{}, By: p.person(ctx, q.By), At: q.At,
		Context: q.Question.Context, Multiple: q.Question.Multiple,
		Yours:       q.Answer == nil && q.WithdrawnAt == nil && rules.Answers(me, q.By),
		WithdrawnAt: q.WithdrawnAt,
	}
	for _, b := range q.Question.Buttons {
		out.Buttons = append(out.Buttons, Button{Label: b.Label, Kind: string(b.Kind), Note: b.Note})
	}
	if a := q.Answer; a != nil {
		out.Answer = &Answer{Button: a.Button, Picks: a.Picks, Words: a.Words, By: p.person(ctx, a.By), At: a.At}
		if a.Button != nil && *a.Button < len(q.Question.Buttons) {
			out.Answer.Label = q.Question.Buttons[*a.Button].Label
		}
	}
	return out
}

// task is t as its owner is given it.
func (p Personal) task(ctx context.Context, t personaltask.Task) Task {
	rules := t.Rules()
	out := Task{
		ID: t.ID, Title: t.Title, Text: t.Text, Status: string(t.Status), Stage: string(rules.StageFor(me)),
		Assignee: p.person(ctx, t.Assignee), RequestedBy: p.person(ctx, t.RequestedBy), Mine: t.Assignee == me,
		Accountable: p.optional(ctx, t.Accountable), Next: p.optional(ctx, t.Next),
		Links: append([]string{}, t.Links...), Comments: len(t.Comments), Moves: []string{},
		Origin: t.Origin, Writes: rules.Writes(me), Deletes: rules.Deletes(me), Version: t.Version,
		CreatedAt: t.CreatedAt, DoneAt: t.DoneAt,
	}
	if t.Due != nil {
		out.Due = t.Due.Start
	}
	if last := t.LastMove(); last.ID != "" {
		out.Last = p.move(ctx, last)
	}
	for _, m := range rules.MovesOf(me) {
		out.Moves = append(out.Moves, string(m))
	}
	for _, q := range t.Questions {
		if q.Answer == nil && q.WithdrawnAt == nil {
			out.Questions++
		}
	}
	return out
}

// preview is what the link leads to. A page of the personal space alone
// has a title to give.
func (p Personal) preview(ctx context.Context, link string) LinkPreview {
	out := LinkPreview{Link: link, State: "hidden"}
	o, err := task.ParseOrigin(link)
	if err != nil || o.Kind != task.OriginPage {
		return out
	}
	n, err := p.Pages.Node(ctx, me, o.Page)
	switch {
	case err == nil:
		out.State, out.Kind, out.Title = "read", string(o.Kind), n.Name
	case !errorx.IsKind(err, errorx.KindNotFound):
		out.State = "unavailable"
	}
	return out
}

func question(a *Ask) *task.Question {
	if a == nil {
		return nil
	}
	out := &task.Question{Text: a.Text, Context: a.Context, Multiple: a.Multiple}
	for _, b := range a.Buttons {
		out.Buttons = append(out.Buttons, task.Button{Label: b.Label, Kind: task.ButtonKind(b.Kind), Note: b.Note})
	}
	return out
}
