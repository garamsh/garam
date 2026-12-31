package bottool_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/task"
)

// observed is the personal tasks as a test makes and reads them beside
// the tools.
type observed struct {
	*personaltask.Store
}

// id is a named ID, as the tools and the app write one.
type id struct{ ID string }

// shown is a task as a test looks at it.
type shown struct {
	Page, Title, Body, Origin string
	Assignee, RequestedBy     id
	Next                      *id
	Stage                     cowork.Stage
	Questions                 int
	Last                      struct {
		ID string
		By id
	}
}

type shownList struct{ Tasks []shown }

func show(t personaltask.Task, who string) shown {
	out := shown{
		Page: t.ID, Title: t.Title, Body: t.Text, Origin: t.Origin,
		Assignee: id{t.Assignee}, RequestedBy: id{t.RequestedBy},
		Stage: cowork.Stage(t.Rules().StageFor(who)),
	}
	if t.Next != "" {
		out.Next = &id{t.Next}
	}
	for _, q := range t.Questions {
		if q.Answer == nil && q.WithdrawnAt == nil {
			out.Questions++
		}
	}
	last := t.LastMove()
	out.Last.ID, out.Last.By = last.ID, id{last.By}
	return out
}

func asked(a *document.TaskQuestionDraft) *task.Question {
	if a == nil {
		return nil
	}
	out := &task.Question{Text: a.Text}
	for _, b := range a.Buttons {
		out.Buttons = append(out.Buttons, task.Button{Label: b.Label, Kind: task.ButtonKind(b.Kind), Note: b.Note})
	}
	return out
}

func (o *observed) Give(ctx context.Context, who string, d document.TaskDraft) (shown, error) {
	return o.giveAt(ctx, uuid.NewString(), who, d)
}

// giveAt gives the task under the ID at, as the one copied from the
// page at is kept.
func (o *observed) giveAt(ctx context.Context, at, who string, d document.TaskDraft) (shown, error) {
	t, err := o.Store.Give(ctx, personaltask.Gift{
		ID: at, By: who, To: d.Assignee, Title: d.Title, Text: d.Body, Ask: asked(d.Ask),
	})
	return show(t, who), err
}

func (o *observed) Move(ctx context.Context, who, at string, d document.TaskMoveDraft) (shown, error) {
	t, err := o.Store.Move(ctx, at, who, personaltask.Step{
		Move: task.Move(d.Move), Over: d.Over, To: d.To, Note: d.Note, Ask: asked(d.Ask),
	})
	return show(t, who), err
}

func (o *observed) Answer(ctx context.Context, who, at, question string, d document.TaskAnswerDraft) (shown, error) {
	t, err := o.Store.Answer(ctx, at, who, question, personaltask.Response{Button: d.Button, Words: d.Words, Over: d.Over})
	return show(t, who), err
}

// personal is the tools' own view of the tasks.
func (o *observed) personal() bottool.PersonalTasks {
	return bottool.PersonalTasks{Store: o.Store, People: anyone{}}
}

func (o *observed) Questions(ctx context.Context, who, at string) ([]tasktool.Question, error) {
	return o.personal().Questions(ctx, who, at)
}

// named are the tasks that name who as a party.
func (o *observed) named(ctx context.Context, who string) ([]personaltask.Task, error) {
	all, _, err := o.List(ctx)
	return slices.DeleteFunc(all, func(t personaltask.Task) bool { return !slices.Contains(t.Rules().Parties(), who) }), err
}

func (o *observed) Tasks(ctx context.Context, who string) (shownList, error) {
	all, err := o.named(ctx, who)
	out := shownList{Tasks: []shown{}}
	for _, t := range all {
		out.Tasks = append(out.Tasks, show(t, who))
	}
	return out, err
}

func (o *observed) Task(ctx context.Context, who, at string) (shown, error) {
	t, err := o.Get(ctx, at)
	if err == nil && !slices.Contains(t.Rules().Parties(), who) && !slices.Contains(t.Readers, who) {
		err = personaltask.ErrUnknown
	}
	return show(t, who), err
}

func (o *observed) History(ctx context.Context, at string) ([]personaltask.Move, error) {
	t, err := o.Get(ctx, at)
	return t.Moves, err
}

// Notices are what the tasks tell who.
func (o *observed) Notices(ctx context.Context, who string) ([]personaltask.Notice, error) {
	all, _, err := o.List(ctx)
	var out []personaltask.Notice
	for _, t := range all {
		if n, ok := t.Notices[who]; ok {
			out = append(out, n)
		}
	}
	return out, err
}

// rewrite changes the words of the task at, as the app does.
func (o *observed) rewrite(t *testing.T, at string, change func(*personaltask.Task)) {
	t.Helper()
	now := time.Now().UTC()
	_, err := o.Change(t.Context(), at, 0, func(kept *personaltask.Task) error {
		change(kept)
		kept.ChangedAt = now
		return nil
	})
	require.NoError(t, err)
}
