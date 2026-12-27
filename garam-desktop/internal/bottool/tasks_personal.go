package bottool

import (
	"context"
	"errors"
	"slices"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// PersonalTasks is the tasks of the owner's personal Cowork as a bot of
// theirs works them.
type PersonalTasks struct {
	Service *document.TaskService
	// Cowork reads the pages the tasks are.
	Cowork PersonalCowork
}

var _ OwnersTasks = PersonalTasks{}

// As implements Tasks.
func (p PersonalTasks) As(bot, chat string) tasktool.Tasks {
	return personalTasks{PersonalTasks: p, bot: bot, chat: chat}
}

// Questions implements Tasks.
func (p PersonalTasks) Questions(ctx context.Context, bot, id string) ([]tasktool.Question, error) {
	all, err := p.Service.Questions(ctx, bot, id)
	if err != nil {
		return nil, err
	}
	out := make([]tasktool.Question, 0, len(all))
	for _, q := range all {
		out = append(out, personalQuestion(q))
	}
	return out, nil
}

// Found implements Tasks.
func (p PersonalTasks) Found(ctx context.Context, bot, id string) (Found, error) {
	if _, err := p.Cowork.Node(ctx, bot, id); err != nil {
		return Found{}, err
	}
	seen, err := p.Service.Seen(ctx, id)
	if err != nil {
		return Found{}, err
	}
	history, err := p.Service.History(ctx, id)
	if err != nil {
		return Found{}, err
	}
	out := Found{Seen: seen}
	if len(history) > 0 {
		out.Over = history[len(history)-1].ID
	}
	t, err := p.Service.Task(ctx, bot, id)
	if errors.Is(err, cowork.ErrTask) {
		return out, nil
	}
	if err != nil {
		return Found{}, err
	}
	out.Parties = Parties(personalTask(t))
	return out, nil
}

// Asked implements OwnersTasks.
func (p PersonalTasks) Asked(ctx context.Context, bot, id string, ask tasktool.Ask) (tasktool.Task, bool, error) {
	var tasks []document.Task
	if id != "" {
		t, err := p.Service.Task(ctx, bot, id)
		if err != nil {
			return tasktool.Task{}, false, err
		}
		tasks = []document.Task{t}
	} else {
		open, err := p.Service.Tasks(ctx, bot)
		if err != nil {
			return tasktool.Task{}, false, err
		}
		tasks = open.Tasks
	}
	for _, t := range tasks {
		if t.Questions == 0 {
			continue
		}
		questions, err := p.Questions(ctx, participant.OwnerID, t.Page)
		if err != nil {
			return tasktool.Task{}, false, err
		}
		for _, q := range questions {
			// Yours is the owner's here: it is open, and theirs to answer.
			if q.Yours && q.By.ID == bot && q.Text == ask.Text && slices.Equal(q.Buttons, ask.Buttons) {
				return personalTask(t), true, nil
			}
		}
	}
	return tasktool.Task{}, false, nil
}

// Did implements OwnersTasks.
func (p PersonalTasks) Did(ctx context.Context, id, key string) (bool, error) {
	return p.Service.Did(ctx, id, key)
}

// GiveApproved implements Tasks.
func (p PersonalTasks) GiveApproved(ctx context.Context, bot, key string, d tasktool.Draft) error {
	draft := personalDraft(d)
	draft.Key = key
	_, err := moved(p.Service.Give(ctx, bot, draft))
	return err
}

// MoveApproved implements Tasks.
func (p PersonalTasks) MoveApproved(
	ctx context.Context, bot, key, id string, seen document.TaskSeen, d tasktool.MoveDraft,
) error {
	draft := personalMoveDraft(d)
	draft.Key, draft.Seen = key, &seen
	_, err := moved(p.Service.Move(ctx, bot, id, draft))
	return err
}

// personalTasks is PersonalTasks as one bot, in the owner's chat of the
// message chat where there is one.
type personalTasks struct {
	PersonalTasks
	bot, chat string
	// key is the ID a new task's page takes, empty for one made for it.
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

func personalPerson(p document.TaskPerson) tasktool.Person {
	out := tasktool.Person{ID: p.ID, Name: p.Name, Bot: p.Bot, Standing: tasktool.StandingUnknown}
	switch {
	case p.ID == participant.OwnerID:
		out.Standing = tasktool.StandingOwner
	case p.Bot:
		out.Standing = tasktool.StandingOwnersBot
	}
	return out
}

func personalOptional(p *document.TaskPerson) *tasktool.Person {
	if p == nil {
		return nil
	}
	out := personalPerson(*p)
	return &out
}

func personalMove(m document.TaskMove) tasktool.Move {
	return tasktool.Move{
		ID: m.ID, Move: m.Move, By: personalPerson(m.By), At: m.At, Status: string(m.Status),
		To: personalOptional(m.To), Note: m.Note, Question: m.Question,
	}
}

func personalQuestion(q document.TaskQuestion) tasktool.Question {
	out := tasktool.Question{
		ID: q.ID, Text: q.Text, By: personalPerson(q.By), At: q.At, Yours: q.Yours, Withdrawn: q.WithdrawnAt != nil,
	}
	for _, b := range q.Buttons {
		out.Buttons = append(out.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: b.Note})
	}
	if a := q.Answer; a != nil {
		out.Answer = &tasktool.Answer{Button: a.Button, Label: a.Label, Words: a.Words, By: personalPerson(a.By), At: a.At}
	}
	return out
}

func personalTask(t document.Task) tasktool.Task {
	out := tasktool.Task{
		ID: t.Page, Title: t.Title, Status: string(t.Status), Stage: string(t.Stage),
		Assignee: personalPerson(t.Assignee), RequestedBy: personalPerson(t.RequestedBy),
		Accountable: personalOptional(t.Accountable), Next: personalOptional(t.Next),
		Last: personalMove(t.Last), OpenQuestions: t.Questions,
	}
	if t.Due != nil {
		out.Due = t.Due.Start
	}
	for _, m := range t.Moves {
		out.Moves = append(out.Moves, string(m))
	}
	return out
}

// personalAsk is a question as the personal Cowork takes it.
func personalAsk(a *tasktool.Ask) *document.TaskQuestionDraft {
	if a == nil {
		return nil
	}
	out := &document.TaskQuestionDraft{Text: a.Text}
	for _, b := range a.Buttons {
		out.Buttons = append(out.Buttons, document.TaskButton{Label: b.Label, Kind: cowork.ButtonKind(b.Kind), Note: b.Note})
	}
	return out
}

func personalDraft(d tasktool.Draft) document.TaskDraft {
	return document.TaskDraft{
		Parent: d.Parent, Title: d.Title, Body: d.Body, Assignee: d.Assignee, Due: d.Due, Ask: personalAsk(d.Ask),
	}
}

func personalMoveDraft(d tasktool.MoveDraft) document.TaskMoveDraft {
	return document.TaskMoveDraft{Move: cowork.Move(d.Move), Over: d.Over, To: d.To, Note: d.Note, Ask: personalAsk(d.Ask)}
}

// moved answers t, or the refusal of a write that did not name the last
// move as tasktool has it.
func moved(t document.Task, err error) (tasktool.Task, error) {
	if errors.Is(err, document.ErrTaskMoved) {
		return tasktool.Task{}, errorx.Wrap(tasktool.ErrMoved, "write the task", errorx.KindFailedPrecondition)
	}
	if err != nil {
		return tasktool.Task{}, err
	}
	return personalTask(t), nil
}

// Self implements tasktool.Tasks.
func (p personalTasks) Self(ctx context.Context) (string, error) { return p.Cowork.Self(ctx, p.bot) }

// List implements tasktool.Tasks.
func (p personalTasks) List(ctx context.Context, done bool) (tasktool.List, error) {
	var tasks []document.Task
	if done {
		all, err := p.Service.DoneTasks(ctx, p.bot)
		if err != nil {
			return tasktool.List{}, err
		}
		tasks = all
	} else {
		open, err := p.Service.Tasks(ctx, p.bot)
		if err != nil {
			return tasktool.List{}, err
		}
		tasks = open.Tasks
	}
	out := tasktool.List{More: len(tasks) > maxListed}
	for _, t := range tasks[:min(len(tasks), maxListed)] {
		out.Tasks = append(out.Tasks, personalTask(t))
	}
	return out, nil
}

// Read implements tasktool.Tasks.
func (p personalTasks) Read(ctx context.Context, id string) (tasktool.Page, error) {
	n, err := p.Cowork.Node(ctx, p.bot, id)
	if err != nil {
		return tasktool.Page{}, err
	}
	// The task is read before what happened to it, so a move made
	// between the two leaves the bot an over that is refused.
	t, err := p.Service.Task(ctx, p.bot, id)
	if err != nil {
		return tasktool.Page{}, err
	}
	history, err := p.Service.History(ctx, id)
	if err != nil {
		return tasktool.Page{}, err
	}
	out := tasktool.Page{
		// A page that keeps as many moves as it may has dropped earlier
		// ones.
		Task: personalTask(t), Body: n.Body, More: len(history) >= document.MaxTaskMoves,
		Editor: personalPerson(document.TaskPerson{ID: n.Editor, Bot: !document.IsPerson(n.Editor)}),
	}
	for _, m := range history {
		out.Moves = append(out.Moves, personalMove(m))
	}
	out.Questions, err = p.Questions(ctx, p.bot, id)
	return out, err
}

// Give implements tasktool.Tasks. A task given in the owner's chat was
// asked for by the owner, and made from the message that asked.
func (p personalTasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	draft := personalDraft(d)
	draft.Key = p.key
	if p.chat != "" {
		draft.ForOwner = participant.OwnerID
		draft.Origin = cowork.Origin{Kind: cowork.OriginChat, ID: p.chat}.String()
	}
	return moved(p.Service.Give(ctx, p.bot, draft))
}

// Move implements tasktool.Tasks.
func (p personalTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	return moved(p.Service.Move(ctx, p.bot, id, personalMoveDraft(d)))
}

// Answer implements tasktool.Tasks.
func (p personalTasks) Answer(ctx context.Context, id, question string, d tasktool.AnswerDraft) (tasktool.Task, error) {
	_, err := p.Service.Answer(ctx, p.bot, id, question, document.TaskAnswerDraft{Button: d.Button, Words: d.Words, Over: &d.Over})
	if err != nil {
		return moved(document.Task{}, err)
	}
	return moved(p.Service.Task(ctx, p.bot, id))
}
