package inbox

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/task"
)

// me is who the person is in their own space.
const me = participant.OwnerID

// told are the moves that make a row. Taking a task, progress and
// waiting are the task's to show (ADR-0475 decision 9).
var told = []string{"assign", "return", "ask", "answer", "finish", "reopen", "unassign"}

// Tasks are the rows of the personal tasks, read off their records.
type Tasks struct {
	Store *personaltask.Store
	// People names who did what a row tells.
	People document.Participants
}

// Rows answers a row for each thing another did in a task that names
// the owner, and for each comment that mentions them: those since the
// time given and every one that is the owner's turn. None is marked.
// unopened are the IDs of the tasks whose record does not open.
func (t Tasks) Rows(ctx context.Context, since time.Time) (rows []Row, unopened []string, err error) {
	all, unopened, err := t.Store.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, kept := range all {
		for _, r := range t.of(ctx, kept) {
			if r.Turn == TurnYours || !r.At.Before(since) {
				rows = append(rows, r)
			}
		}
	}
	return rows, unopened, nil
}

// Settle answers the marks the rows of the tasks ids start with, as the
// move off the pages made them: what waits for the owner is new, what
// happened before is read, and what they had put off stays put off
// (ADR-0475 decision 20).
func (t Tasks) Settle(ctx context.Context, ids []string) (map[string]Mark, error) {
	out := map[string]Mark{}
	if len(ids) == 0 {
		return out, nil
	}
	all, _, err := t.Store.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, kept := range all {
		if !slices.Contains(ids, kept.ID) {
			continue
		}
		for _, r := range t.of(ctx, kept) {
			m := Mark{Read: r.Turn != TurnYours, Later: kept.Later[me]}
			if m.Read || !m.Later.IsZero() {
				out[r.ID] = m
			}
		}
	}
	return out, nil
}

// Gone answers those of the row IDs whose task is no longer kept.
func (t Tasks) Gone(ctx context.Context, ids []string) ([]string, error) {
	all, unopened, err := t.Store.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, kept := range all {
		unopened = append(unopened, kept.ID)
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		rest, ok := strings.CutPrefix(id, own)
		_, rest, _ = strings.Cut(rest, ":")
		kept, _, _ := strings.Cut(rest, ":")
		return !ok || slices.Contains(unopened, kept)
	}), nil
}

// of is the rows of one task.
func (t Tasks) of(ctx context.Context, kept personaltask.Task) []Row {
	// What came to the owner stays after they answered it or handed the
	// task on, when they may be in it no longer.
	party := kept.In(me) || slices.ContainsFunc(kept.Moves, func(m personaltask.Move) bool {
		return m.To == me || m.By == me
	})
	var out []Row
	for _, m := range kept.Moves {
		if party && m.By != me && slices.Contains(told, m.Move) {
			out = append(out, t.moved(ctx, kept, m))
		}
	}
	for _, c := range kept.Comments {
		mentioned := slices.Contains(task.Mentions(c.Body), me)
		if c.By != me && (party || mentioned) {
			out = append(out, t.commented(ctx, kept, c, mentioned))
		}
	}
	return out
}

// row is what every row of kept has.
func (t Tasks) row(ctx context.Context, kept personaltask.Task, by string, at time.Time) Row {
	return Row{
		At: at, Kind: "task", Link: "task:" + kept.ID, From: t.sender(ctx, by), Title: kept.Title,
		Turn: TurnNone, Reply: "comment", Preview: "read",
	}
}

func (t Tasks) moved(ctx context.Context, kept personaltask.Task, m personaltask.Move) Row {
	out := t.row(ctx, kept, m.By, m.At)
	out.ID = own + "task:" + kept.ID + ":" + m.ID
	out.Of = Subject{Type: "move", ID: m.ID, Move: m.Move}
	out.Line = firstLine(m.Note)
	rules := kept.Rules()
	i := slices.IndexFunc(kept.Questions, func(q personaltask.Question) bool { return q.ID == m.Question })
	if i >= 0 {
		q := kept.Questions[i]
		if out.Line == "" {
			out.Line = firstLine(q.Question.Text)
		}
		switch {
		case q.Answer != nil:
			out.Outcome = &Outcome{At: q.Answer.At, By: t.sender(ctx, q.Answer.By), Words: q.Answer.Words}
			if b := q.Answer.Button; b != nil && *b < len(q.Question.Buttons) {
				out.Outcome.Label = q.Question.Buttons[*b].Label
			}
		case q.WithdrawnAt != nil:
			out.Outcome = &Outcome{At: *q.WithdrawnAt, TakenBack: true}
		case rules.Answers(me, q.By):
			out.Ask = &Ask{Question: q.ID, Text: q.Question.Text, Buttons: []worktask.Button{}}
			for _, b := range q.Question.Buttons {
				out.Ask.Buttons = append(out.Ask.Buttons,
					worktask.Button{Label: b.Label, Kind: string(b.Kind), Note: b.Note})
			}
			out.Turn, out.Reply = TurnYours, "answer"
		}
	}
	// A task given, returned or answered is the reader's while its stage
	// is, and only the last such move says so: a move that makes no row,
	// as a question taken back, does not take the turn away.
	if m.ID == handed(kept) && rules.StageFor(me) == task.StageYours {
		out.Turn = TurnYours
	}
	return out
}

// handed is the ID of the last move that gave, returned or answered the
// task.
func handed(kept personaltask.Task) string {
	for _, m := range slices.Backward(kept.Moves) {
		if m.Move == "assign" || m.Move == "return" || m.Move == "answer" {
			return m.ID
		}
	}
	return ""
}

func (t Tasks) commented(ctx context.Context, kept personaltask.Task, c personaltask.Comment, mentioned bool) Row {
	out := t.row(ctx, kept, c.By, c.At)
	out.ID = own + "comment:" + kept.ID + ":" + c.ID
	out.Of = Subject{Type: "comment", ID: c.ID, Mentioned: mentioned}
	out.Line, out.Edited = firstLine(c.Body), c.EditedAt != nil
	return out
}

func (t Tasks) sender(ctx context.Context, id string) *Sender {
	// The personal space has no organization to stand in.
	out := &Sender{ID: id, Bot: !document.IsPerson(id), Standing: "unknown"}
	if found, err := t.People.Resolve(ctx, id); err == nil {
		out.Name = found.Name
	}
	return out
}

// lineRunes is how long the one line of a row may be.
const lineRunes = 200

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(line); len(r) > lineRunes {
		line = string(r[:lineRunes])
	}
	return line
}
