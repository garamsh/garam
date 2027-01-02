package inbox

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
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
	// Reader is whose rows these are, the owner's where empty.
	Reader string
}

func (t Tasks) reader() string {
	if t.Reader == "" {
		return me
	}
	return t.Reader
}

// Rows answers a row for each thing another did in a task that names
// the reader, and for each comment that mentions them: those since the
// time given and every one that is the reader's turn. A bot has none of
// a task it is not in. None is marked.
// unopened are the IDs of the tasks whose record does not open.
func (t Tasks) Rows(ctx context.Context, since time.Time) (rows []Row, unopened []string, err error) {
	all, unopened, err := t.Store.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	diverged := t.diverged(ctx)
	for _, kept := range all {
		of := t.of(ctx, kept)
		if at, ok := diverged[kept.ID]; ok {
			of = append(of, t.splitFrom(ctx, kept, at))
		}
		for _, r := range of {
			if r.Turn == TurnYours || !r.At.Before(since) {
				rows = append(rows, r)
			}
		}
	}
	return rows, unopened, nil
}

// diverged are the tasks whose page holds other words than they do, with
// when each was last found written (ADR-0475 decision 20). That is the
// owner's to hear, and no bot's. Where the list of the pages moved does
// not open, the Inbox lists the rest.
func (t Tasks) diverged(ctx context.Context) map[string]time.Time {
	if t.reader() != me {
		return nil
	}
	out, err := t.Store.Diverged(ctx)
	if err != nil {
		slog.WarnContext(ctx, "which pages changed since their tasks was not read", "error", err)
	}
	return out
}

// splitFrom is the row that says so of kept. Its ID holds the time, so
// each writing is said once.
func (t Tasks) splitFrom(ctx context.Context, kept personaltask.Task, at time.Time) Row {
	out := t.row(ctx, kept, me, at)
	out.ID = own + "diverged:" + kept.ID + ":" + strconv.FormatInt(at.UnixNano(), 10)
	out.Of = Subject{Type: "event", Event: EventDiverged, ID: kept.ID}
	out.From, out.Reply = nil, "none"
	return out
}

// Settle answers the marks the rows of the tasks ids start with, as the
// move off the pages made them: what waits for the owner is new, what
// happened before is read, and what they had put off stays put off
// (ADR-0475 decision 20). The marks of the rows of a bot in those tasks
// are keyed by BotMarkID.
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
		for _, reader := range append([]string{me}, botsIn(kept)...) {
			for _, r := range (Tasks{Store: t.Store, People: t.People, Reader: reader}).of(ctx, kept) {
				m, id := Mark{Read: r.Turn != TurnYours}, r.ID
				if reader == me {
					m.Later = kept.Later[me]
				} else {
					id = BotMarkID(reader, id)
				}
				if m.Read || !m.Later.IsZero() {
					out[id] = m
				}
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
		kept, ok := taskOf(id)
		return !ok || slices.Contains(unopened, kept)
	}), nil
}

// botsIn are the bots a task could have rows for.
func botsIn(kept personaltask.Task) []string {
	named := append(kept.Rules().Parties(), kept.Readers...)
	for _, m := range kept.Moves {
		named = append(named, m.By, m.To)
	}
	for _, c := range kept.Comments {
		named = append(named, task.Mentions(c.Body)...)
	}
	slices.Sort(named)
	return slices.DeleteFunc(slices.Compact(named), func(id string) bool {
		return id == "" || document.IsPerson(id)
	})
}

// of is the rows of one task.
func (t Tasks) of(ctx context.Context, kept personaltask.Task) []Row {
	reader := t.reader()
	// A bot has the rows of a task only while it is in it, as read_task
	// opens it (ADR-0475 decision 5).
	if reader != me && !kept.In(reader) {
		return nil
	}
	// What came to the owner stays after they answered it or handed the
	// task on, when they may be in it no longer.
	party := kept.In(reader) || slices.ContainsFunc(kept.Moves, func(m personaltask.Move) bool {
		return m.To == reader || m.By == reader
	})
	var out []Row
	for _, m := range kept.Moves {
		if party && m.By != reader && slices.Contains(told, m.Move) {
			out = append(out, t.moved(ctx, kept, m))
		}
	}
	for _, c := range kept.Comments {
		mentioned := slices.Contains(task.Mentions(c.Body), reader)
		if c.By != reader && (party || mentioned) {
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
	out.Line, out.LineBy = FirstLine(m.Note), m.By
	rules := kept.Rules()
	i := slices.IndexFunc(kept.Questions, func(q personaltask.Question) bool { return q.ID == m.Question })
	if i >= 0 {
		q := kept.Questions[i]
		if out.Line == "" {
			out.Line, out.LineBy = FirstLine(q.Question.Text), q.By
		}
		switch {
		case q.Answer != nil:
			out.Outcome = &Outcome{At: q.Answer.At, By: t.sender(ctx, q.Answer.By), Words: q.Answer.Words}
			if b := q.Answer.Button; b != nil && *b < len(q.Question.Buttons) {
				out.Outcome.Label = q.Question.Buttons[*b].Label
			}
		case q.WithdrawnAt != nil:
			out.Outcome = &Outcome{At: *q.WithdrawnAt, TakenBack: true}
		case rules.Answers(t.reader(), q.By):
			out.Ask = &Ask{
				Question: q.ID, Text: q.Question.Text, Buttons: []worktask.Button{},
				Context: q.Question.Context, Multiple: q.Question.Multiple,
			}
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
	if m.ID == handed(kept) && rules.StageFor(t.reader()) == task.StageYours {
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
	out.Line, out.LineBy, out.Edited = FirstLine(c.Body), c.By, c.EditedAt != nil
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

// FirstLine is the one line a row says of s.
func FirstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(line); len(r) > lineRunes {
		line = string(r[:lineRunes])
	}
	return line
}
