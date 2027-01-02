package bottool

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// PersonalTasks is the owner's personal tasks as a bot of theirs works
// them: records of their own beside the pages (ADR-0475 decision 19). A
// bot reads and writes the tasks it is in, and writes no page.
type PersonalTasks struct {
	Store *personaltask.Store
	// People names whom a task names, and refuses one that is nobody.
	People document.Participants
	// Cowork reads the pages a task links.
	Cowork PersonalCowork
	// Moved says the tasks have been made of the pages that were tasks.
	// Nil means they have.
	Moved func() bool
}

// errMoving is told in place of "there is none": the task asked for may
// not be a record yet.
var errMoving = errorx.New(errorx.KindUnavailable,
	"the tasks are being moved to their new place: try again in a little while")

func (p PersonalTasks) moving() error {
	if p.Moved != nil && !p.Moved() {
		return errMoving
	}
	return nil
}

var _ OwnersTasks = PersonalTasks{}

// As implements Tasks.
func (p PersonalTasks) As(bot, chat string) tasktool.Tasks {
	return personalTasks{PersonalTasks: p, bot: bot, chat: chat}
}

// inside are those In says are in t.
func inside(t personaltask.Task) []string {
	out := append(t.Rules().Parties(), t.Readers...)
	for _, q := range t.Questions {
		if q.To != "" {
			out = append(out, q.To)
		}
	}
	return out
}

// read is the task id where who reads it. One who does not is told
// there is none.
func (p PersonalTasks) read(ctx context.Context, who, id string) (personaltask.Task, error) {
	if err := p.moving(); err != nil {
		return personaltask.Task{}, err
	}
	t, err := p.Store.Get(ctx, id)
	if err != nil {
		return personaltask.Task{}, err
	}
	if !t.In(who) {
		return personaltask.Task{}, personaltask.ErrUnknown
	}
	return t, nil
}

// Questions implements Tasks.
func (p PersonalTasks) Questions(ctx context.Context, bot, id string) ([]tasktool.Question, error) {
	t, err := p.read(ctx, bot, id)
	if err != nil {
		return nil, err
	}
	return p.questions(ctx, bot, t), nil
}

// Reply keeps the owner's answer to a question, a button by its label
// or words, over whatever the task's last move is.
func (p PersonalTasks) Reply(ctx context.Context, id, question, pick, words string) error {
	t, err := p.read(ctx, participant.OwnerID, id)
	if err != nil {
		return err
	}
	r := personaltask.Response{Words: words}
	if words == "" {
		for _, q := range t.Questions {
			if q.ID != question {
				continue
			}
			for i, b := range q.Question.Buttons {
				if b.Label == pick {
					r.Button = &i
				}
			}
		}
		if r.Button == nil {
			return personaltask.ErrUnknownQuestion
		}
	}
	_, err = p.Store.Answer(ctx, id, participant.OwnerID, question, r)
	return err
}

// seenTask is what an approval holds the task to.
func seenTask(t personaltask.Task) document.TaskSeen {
	return document.TaskSeen{Version: t.Version, Title: t.Title, Body: t.Text}
}

// Found implements Tasks.
func (p PersonalTasks) Found(ctx context.Context, bot, id string) (Found, error) {
	t, err := p.read(ctx, bot, id)
	if err != nil {
		return Found{}, err
	}
	return Found{
		Seen: seenTask(t), Over: t.LastMove().ID, Parties: t.Rules().Parties(),
		In: inside(t),
	}, nil
}

// Any implements OwnersTasks.
func (p PersonalTasks) Any(ctx context.Context, id string) (tasktool.Detail, bool, error) {
	t, err := p.Store.Get(ctx, id)
	if errors.Is(err, personaltask.ErrUnknown) || errors.Is(err, personaltask.ErrID) {
		return tasktool.Detail{}, false, nil
	}
	if err != nil {
		return tasktool.Detail{}, false, err
	}
	return p.detail(ctx, t.Assignee, t), true, nil
}

// Asked implements OwnersTasks.
func (p PersonalTasks) Asked(ctx context.Context, bot, id string, ask tasktool.Ask) (tasktool.Task, bool, error) {
	var tasks []personaltask.Task
	if id != "" {
		t, err := p.read(ctx, bot, id)
		if err != nil {
			return tasktool.Task{}, false, err
		}
		tasks = []personaltask.Task{t}
	} else {
		all, _, err := p.named(ctx, bot)
		if err != nil {
			return tasktool.Task{}, false, err
		}
		tasks = all
	}
	for _, t := range tasks {
		for _, q := range p.questions(ctx, participant.OwnerID, t) {
			// Yours is the owner's here: it is open, and theirs to answer.
			if q.Yours && q.By.ID == bot && q.Text == ask.Text && slices.Equal(q.Buttons, ask.Buttons) {
				return p.task(ctx, bot, t), true, nil
			}
		}
	}
	return tasktool.Task{}, false, nil
}

// Did implements OwnersTasks: the move or the comment key on the task
// id, or where id is empty the task key.
func (p PersonalTasks) Did(ctx context.Context, id, key string) (bool, error) {
	t, err := p.Store.Get(ctx, cmp.Or(id, key))
	if errors.Is(err, personaltask.ErrUnknown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return id == "" ||
		slices.ContainsFunc(t.Moves, func(m personaltask.Move) bool { return m.ID == key }) ||
		slices.ContainsFunc(t.Comments, func(c personaltask.Comment) bool { return c.ID == key }), nil
}

// GiveApproved implements Tasks.
func (p PersonalTasks) GiveApproved(ctx context.Context, bot, key string, d tasktool.Draft) error {
	_, err := p.give(ctx, bot, "", key, d)
	return err
}

// MoveApproved implements Tasks.
func (p PersonalTasks) MoveApproved(
	ctx context.Context, bot, key, id string, seen document.TaskSeen, d tasktool.MoveDraft,
) error {
	t, err := p.read(ctx, bot, id)
	if err != nil {
		return err
	}
	if t.Title != seen.Title || t.Text != seen.Body {
		return tasktool.ErrMoved
	}
	_, err = p.move(ctx, bot, key, id, t.Version, d)
	return err
}

// CommentApproved implements OwnersTasks.
func (p PersonalTasks) CommentApproved(ctx context.Context, bot, key, id, body string) error {
	if _, err := p.read(ctx, bot, id); err != nil {
		return err
	}
	_, err := p.Store.Comment(ctx, id, bot, key, body)
	return err
}

// check refuses one a call names who is neither this PC's person nor
// one of its bots, named by their ID.
func (p PersonalTasks) check(ctx context.Context, who ...string) error {
	for _, id := range who {
		if id == "" {
			continue
		}
		found, err := p.People.Resolve(ctx, id)
		// A group's ID resolves to its lead, which is not who was named.
		if err == nil && (found.ID != id || found.Kind != participant.KindBot && !document.IsPerson(id)) {
			err = participant.ErrUnknown
		}
		if err != nil {
			return errorx.Wrap(err, "name a participant of the task")
		}
	}
	return nil
}

func (p PersonalTasks) give(ctx context.Context, bot, chat, key string, d tasktool.Draft) (personaltask.Task, error) {
	if err := p.moving(); err != nil {
		return personaltask.Task{}, err
	}
	if err := p.check(ctx, append([]string{d.Assignee}, d.Helpers...)...); err != nil {
		return personaltask.Task{}, err
	}
	g := personaltask.Gift{
		ID: cmp.Or(key, uuid.NewString()), By: bot, To: d.Assignee,
		Title: d.Title, Text: d.Text, Due: d.Due, Helpers: d.Helpers,
		Links: pageLinks(d.Links), Ask: taskQuestion(d.Ask),
	}
	if chat != "" {
		g.ForOwner = participant.OwnerID
		g.Origin = task.Origin{Kind: task.OriginChat, ID: chat}.String()
	}
	return p.Store.Give(ctx, g)
}

func (p PersonalTasks) move(
	ctx context.Context, bot, key, id string, read int, d tasktool.MoveDraft,
) (personaltask.Task, error) {
	if _, err := p.read(ctx, bot, id); err != nil {
		return personaltask.Task{}, err
	}
	if err := p.check(ctx, d.To); err != nil {
		return personaltask.Task{}, err
	}
	t, err := p.Store.Move(ctx, id, bot, personaltask.Step{
		Move: task.Move(d.Move), Over: d.Over, Read: read, To: d.To, Note: d.Note, Ask: taskQuestion(d.Ask), Key: key,
	})
	return t, movedOn(err)
}

// movedOn is err, a write over a task that changed as tasktool has it.
func movedOn(err error) error {
	if errors.Is(err, personaltask.ErrMoved) || errors.Is(err, task.ErrChanged) {
		return errorx.Wrap(tasktool.ErrMoved, "write the task", errorx.KindFailedPrecondition)
	}
	return err
}

// pageLinks are links as a task keeps them: a page's ID as the link of
// that page.
func pageLinks(links []string) []string {
	if len(links) == 0 {
		return nil
	}
	out := make([]string, len(links))
	for i, l := range links {
		if _, err := task.ParseOrigin(l); err != nil {
			l = task.Origin{Kind: task.OriginPage, Page: l}.String()
		}
		out[i] = l
	}
	return out
}

func taskQuestion(a *tasktool.Ask) *task.Question {
	if a == nil {
		return nil
	}
	out := &task.Question{Text: a.Text}
	for _, b := range a.Buttons {
		out.Buttons = append(out.Buttons, task.Button{Label: b.Label, Kind: task.ButtonKind(b.Kind), Note: b.Note})
	}
	return out
}

// named are the tasks that name who as a party.
func (p PersonalTasks) named(ctx context.Context, who string) ([]personaltask.Task, int, error) {
	if err := p.moving(); err != nil {
		return nil, 0, err
	}
	all, unopened, err := p.Store.List(ctx)
	if err != nil {
		return nil, 0, err
	}
	return slices.DeleteFunc(all, func(t personaltask.Task) bool {
		return !slices.Contains(t.Rules().Parties(), who)
	}), len(unopened), nil
}

// person is the participant id, kept by its ID alone where the hub no
// longer has one.
func (p PersonalTasks) person(ctx context.Context, id string) tasktool.Person {
	out := tasktool.Person{ID: id, Bot: id != "" && !document.IsPerson(id), Standing: tasktool.StandingUnknown}
	if found, err := p.People.Resolve(ctx, id); err == nil {
		out.Name = found.Name
	}
	switch {
	case id == participant.OwnerID:
		out.Standing = tasktool.StandingOwner
	case out.Bot:
		out.Standing = tasktool.StandingOwnersBot
	}
	return out
}

func (p PersonalTasks) optional(ctx context.Context, id string) *tasktool.Person {
	if id == "" {
		return nil
	}
	out := p.person(ctx, id)
	return &out
}

func (p PersonalTasks) moveOf(ctx context.Context, m personaltask.Move) tasktool.Move {
	return tasktool.Move{
		ID: m.ID, Move: m.Move, By: p.person(ctx, m.By), At: m.At, Status: string(m.Status),
		To: p.optional(ctx, m.To), Note: m.Note, Question: m.Question,
	}
}

func (p PersonalTasks) questions(ctx context.Context, who string, t personaltask.Task) []tasktool.Question {
	rules := t.Rules()
	out := make([]tasktool.Question, 0, len(t.Questions))
	for _, q := range t.Questions {
		one := tasktool.Question{
			ID: q.ID, Text: q.Question.Text, By: p.person(ctx, q.By), At: q.At,
			Yours:     q.Answer == nil && q.WithdrawnAt == nil && rules.Answers(who, q.By),
			Withdrawn: q.WithdrawnAt != nil,
		}
		for _, b := range q.Question.Buttons {
			one.Buttons = append(one.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: b.Note})
		}
		if a := q.Answer; a != nil {
			one.Answer = &tasktool.Answer{Button: a.Button, Words: a.Words, By: p.person(ctx, a.By), At: a.At}
			if a.Button != nil && *a.Button < len(q.Question.Buttons) {
				one.Answer.Label = q.Question.Buttons[*a.Button].Label
			}
		}
		out = append(out, one)
	}
	return out
}

// task is t as who is given it.
func (p PersonalTasks) task(ctx context.Context, who string, t personaltask.Task) tasktool.Task {
	rules := t.Rules()
	out := tasktool.Task{
		ID: t.ID, Title: t.Title, Status: string(t.Status), Stage: string(rules.StageFor(who)),
		Assignee: p.person(ctx, t.Assignee), RequestedBy: p.person(ctx, t.RequestedBy),
		Accountable: p.optional(ctx, t.Accountable), Next: p.optional(ctx, t.Next),
		Comments: len(t.Comments),
	}
	if t.Due != nil {
		out.Due = t.Due.Start
	}
	for _, h := range t.Helpers {
		out.Helpers = append(out.Helpers, p.person(ctx, h))
	}
	out.Helping = rules.Helps(who)
	if last := t.LastMove(); last.ID != "" {
		out.Last = p.moveOf(ctx, last)
	}
	for _, m := range rules.MovesOf(who) {
		out.Moves = append(out.Moves, string(m))
	}
	for _, q := range t.Questions {
		if q.Answer == nil && q.WithdrawnAt == nil {
			out.OpenQuestions++
		}
	}
	return out
}

// detail is t with what a read of it answers, as who is given it.
func (p PersonalTasks) detail(ctx context.Context, who string, t personaltask.Task) tasktool.Detail {
	out := tasktool.Detail{
		Task: p.task(ctx, who, t), Text: t.Text, Questions: p.questions(ctx, who, t),
		// A task that keeps as many moves as it may has dropped earlier
		// ones.
		More: len(t.Moves) >= document.MaxTaskMoves,
	}
	for _, m := range t.Moves {
		out.Moves = append(out.Moves, p.moveOf(ctx, m))
	}
	for _, c := range t.Comments {
		out.Comments = append(out.Comments, tasktool.Comment{
			ID: c.ID, By: p.person(ctx, c.By), Body: c.Body, At: c.At, Edited: c.EditedAt != nil,
		})
	}
	for _, l := range t.Links {
		out.Links = append(out.Links, p.preview(ctx, who, l))
	}
	return out
}

// preview is what the link leads to as bot may read it. A page alone
// has a title to give.
func (p PersonalTasks) preview(ctx context.Context, bot, link string) tasktool.Link {
	out := tasktool.Link{ID: link, State: "hidden"}
	o, err := task.ParseOrigin(link)
	if err != nil || o.Kind != task.OriginPage {
		return out
	}
	n, err := p.Cowork.Node(ctx, bot, o.Page)
	switch {
	case err == nil:
		out.State, out.Kind, out.Title = "read", string(o.Kind), n.Name
	case !errorx.IsKind(err, errorx.KindNotFound):
		out.State = "unavailable"
	}
	return out
}

// personalTasks is PersonalTasks as one bot, in the owner's chat of the
// message chat where there is one.
type personalTasks struct {
	PersonalTasks
	bot, chat string
	// key is the ID a new task or comment takes, empty for one made for
	// it.
	key string
}

// Keyed implements keyedTasks.
func (p personalTasks) Keyed(id string) tasktool.Tasks {
	p.key = id
	return p
}

// maxListed is how many tasks list_tasks answers, as many as a page of
// the platform's list.
const maxListed = 100

// Self implements tasktool.Tasks.
func (p personalTasks) Self(ctx context.Context) (string, error) { return p.Cowork.Self(ctx, p.bot) }

// List implements tasktool.Tasks: the open tasks in the order of their
// stages, the latest move first within one, or the done ones, the latest
// done first.
func (p personalTasks) List(ctx context.Context, done bool) (tasktool.List, error) {
	all, unopened, err := p.named(ctx, p.bot)
	if err != nil {
		return tasktool.List{}, err
	}
	all = slices.DeleteFunc(all, func(t personaltask.Task) bool { return (t.Status == task.StatusDone) != done })
	stage := func(t personaltask.Task) int { return slices.Index(task.Stages, t.Rules().StageFor(p.bot)) }
	slices.SortStableFunc(all, func(a, b personaltask.Task) int {
		if done {
			return b.LastMove().At.Compare(a.LastMove().At)
		}
		if order := stage(a) - stage(b); order != 0 {
			return order
		}
		if order := b.LastMove().At.Compare(a.LastMove().At); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	out := tasktool.List{More: len(all) > maxListed, Unopened: unopened}
	for _, t := range all[:min(len(all), maxListed)] {
		out.Tasks = append(out.Tasks, p.task(ctx, p.bot, t))
	}
	return out, nil
}

// Read implements tasktool.Tasks.
func (p personalTasks) Read(ctx context.Context, id string) (tasktool.Detail, error) {
	t, err := p.read(ctx, p.bot, id)
	if err != nil {
		return tasktool.Detail{}, err
	}
	return p.detail(ctx, p.bot, t), nil
}

// Give implements tasktool.Tasks. A task given in the owner's chat was
// asked for by the owner, and made from the message that asked.
func (p personalTasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	t, err := p.give(ctx, p.bot, p.chat, p.key, d)
	if err != nil {
		return tasktool.Task{}, err
	}
	return p.task(ctx, p.bot, t), nil
}

// Move implements tasktool.Tasks.
func (p personalTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	t, err := p.move(ctx, p.bot, p.key, id, 0, d)
	if err != nil {
		return tasktool.Task{}, err
	}
	return p.task(ctx, p.bot, t), nil
}

// SetHelpers implements tasktool.Tasks.
func (p personalTasks) SetHelpers(ctx context.Context, id, over string, helpers []string) (tasktool.Task, error) {
	was, err := p.read(ctx, p.bot, id)
	if err != nil {
		return tasktool.Task{}, err
	}
	if was.LastMove().ID != over {
		return tasktool.Task{}, errorx.Wrap(tasktool.ErrMoved, "set who helps", errorx.KindFailedPrecondition)
	}
	added := slices.DeleteFunc(slices.Clone(helpers), func(h string) bool { return slices.Contains(was.Helpers, h) })
	if err := p.check(ctx, added...); err != nil {
		return tasktool.Task{}, err
	}
	t, err := p.Store.SetHelpers(ctx, id, p.bot, helpers, was.Version)
	if err != nil {
		return tasktool.Task{}, movedOn(err)
	}
	return p.task(ctx, p.bot, t), nil
}

// Answer implements tasktool.Tasks.
func (p personalTasks) Answer(ctx context.Context, id, question string, d tasktool.AnswerDraft) (tasktool.Task, error) {
	if _, err := p.read(ctx, p.bot, id); err != nil {
		return tasktool.Task{}, err
	}
	t, err := p.Store.Answer(ctx, id, p.bot, question,
		personaltask.Response{Button: d.Button, Words: d.Words, Over: &d.Over})
	if err != nil {
		return tasktool.Task{}, movedOn(err)
	}
	return p.task(ctx, p.bot, t), nil
}

// Comment implements tasktool.Tasks.
func (p personalTasks) Comment(ctx context.Context, id, body string) (tasktool.Task, error) {
	if _, err := p.read(ctx, p.bot, id); err != nil {
		return tasktool.Task{}, err
	}
	t, err := p.Store.Comment(ctx, id, p.bot, cmp.Or(p.key, uuid.NewString()), body)
	if err != nil {
		return tasktool.Task{}, err
	}
	return p.task(ctx, p.bot, t), nil
}
