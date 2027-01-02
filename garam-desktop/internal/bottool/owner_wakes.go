package bottool

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/task"
)

// OwnerAct is one thing the owner did on a task that reaches a bot.
type OwnerAct struct {
	// ID is the move's or the comment's, which no two acts share.
	ID  string
	Bot string
	// Question is the one answered, empty where the act answers none.
	Question string
}

// OwnerActs are what the owner did on t from since on that reaches a
// bot, whichever screen they did it on: a task given or given on, given
// back, reopened, asked or finished, a helper added, a question answered and a comment
// written. Whether the bot is then woken is the wake rule's to say.
func OwnerActs(t personaltask.Task, since time.Time) []OwnerAct {
	var out []OwnerAct
	add := func(id, to, question string) {
		if to != "" && to != participant.OwnerID {
			out = append(out, OwnerAct{ID: id, Bot: to, Question: question})
		}
	}
	for _, m := range t.Moves {
		if m.By != participant.OwnerID || m.At.Before(since) {
			continue
		}
		switch task.Move(m.Move) {
		case task.MoveAssign, task.MoveAsk, task.MoveReturn, task.MoveJoin:
			add(m.ID, m.To, "")
		case task.MoveReopen:
			add(m.ID, t.Assignee, "")
		case task.MoveFinish:
			add(m.ID, t.RequestedBy, "")
		}
		// An answer's move names the question it answers, and so does
		// an ask's, which is matched above.
		if m.Move == personaltask.MovedAnswer {
			i := slices.IndexFunc(t.Questions, func(q personaltask.Question) bool { return q.ID == m.Question })
			if i >= 0 {
				add(m.ID, t.Questions[i].By, m.Question)
			}
		}
	}
	for _, c := range t.Comments {
		if c.By != participant.OwnerID || c.At.Before(since) {
			continue
		}
		for _, to := range commentWakes(c.Body, append([]string{t.Assignee}, t.Helpers...)...) {
			add(c.ID, to, "")
		}
	}
	return out
}

// TaskWakes tells the wake rule what the owner did on a personal task,
// from whichever screen: as the task is written, and again at the app's
// start for what it died before telling (ADR-0504).
type TaskWakes struct {
	tasks    *personaltask.Store
	messages message.Service
	// answered says whether a card of bot's chat answered the question,
	// which tells the bot itself.
	answered func(ctx context.Context, bot, page, question string) (bool, error)
}

// NewTaskWakes returns the TaskWakes, told of each write of tasks.
func NewTaskWakes(
	tasks *personaltask.Store, messages message.Service,
	answered func(ctx context.Context, bot, page, question string) (bool, error),
) *TaskWakes {
	w := &TaskWakes{tasks: tasks, messages: messages, answered: answered}
	tasks.OnWritten(w.written)
	return w
}

// byCard marks a context whose answer a chat's card makes.
type byCard struct{}

// ByCard is ctx for an answer to a question that a card of a chat makes,
// whose own message tells the bot.
func ByCard(ctx context.Context) context.Context { return context.WithValue(ctx, byCard{}, true) }

func (w *TaskWakes) written(ctx context.Context, t personaltask.Task) {
	// The write is done, and the start tries what fails here again.
	if err := w.tell(ctx, t); err != nil {
		slog.WarnContext(ctx, "a bot was not told of what was done on its task", "task", t.ID, "error", err)
	}
}

// Sweep tells what was done on every task and not yet told.
func (w *TaskWakes) Sweep(ctx context.Context) error {
	all, _, err := w.tasks.List(ctx)
	if err != nil {
		return err
	}
	for _, t := range all {
		if err := w.tell(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

func (w *TaskWakes) tell(ctx context.Context, t personaltask.Task) error {
	since, err := w.messages.ActsSince(ctx)
	if err != nil {
		return err
	}
	for _, a := range OwnerActs(t, since) {
		var told bool
		if a.Question != "" {
			// The card's message is not made yet as its answer is
			// written: the start finds the card answered, or wakes.
			if ctx.Value(byCard{}) != nil {
				continue
			}
			if told, err = w.answered(ctx, a.Bot, t.ID, a.Question); err != nil {
				return err
			}
		}
		if err := w.messages.OwnerActed(ctx, a.Bot, t.ID, a.ID, told); err != nil {
			return err
		}
	}
	return nil
}
