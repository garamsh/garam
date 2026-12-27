package bottool

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// A turn that a hub tool gave outside content marks all it writes from
// then on (ADR-0450 decision 13). What a tool gives is outside where it
// comes from garam-server, or bears the mark. A tool marks the turn
// before it answers with such content, and what the turn wrote before
// it answers for the write; it fails where the mark cannot be kept.

// took marks c's turn where outside is set, or one of items is marked.
func (s *service) took(ctx context.Context, c Call, outside bool, items ...string) error {
	if !outside {
		marked, err := s.messages.ItemsMarked(ctx, items)
		if err != nil || !marked {
			return err
		}
	}
	if err := s.messages.MarkTurn(ctx, c.Bot, c.Task); err != nil {
		return fmt.Errorf("mark the turn: %w", err)
	}
	return nil
}

// left marks items, which c's turn wrote, where the turn is marked.
func (s *service) left(ctx context.Context, c Call, items ...string) error {
	marked, err := s.messages.TurnMarked(ctx, c.Bot, c.Task)
	if err != nil || !marked {
		return err
	}
	if err := s.messages.MarkItems(ctx, items); err != nil {
		return fmt.Errorf("mark what was written: %w", err)
	}
	return nil
}

// answeredBy marks by what a call of a document's or of the board's
// tools was answered with. The board is garam-server's.
func (s *service) answeredBy(ctx context.Context, c Call, value any) error {
	var write bool
	switch c.Name {
	case ListDocuments, ReadDocument, ListSuggestions, ReadDraft, ListVersions, ReadCanvas:
	case CreateDocument, ChangeDocument, SuggestChange, DecideSuggestion, WriteDraft, DecideDraft, UndoVersion:
		write = true
	default:
		if isBoardTool(c.Name) {
			return s.took(ctx, c, true)
		}
		return nil
	}
	items, err := documentsOf(c.Arguments, value)
	if err != nil {
		return err
	}
	if err := s.took(ctx, c, false, items...); err != nil || !write {
		return err
	}
	return s.left(ctx, c, items...)
}

// documentsOf answers the IDs of the documents, suggestions and draft
// copies that a call named and was answered with.
func documentsOf(arguments json.RawMessage, value any) ([]string, error) {
	type named struct {
		ID       string `json:"id"`
		Document string `json:"document"`
		Draft    string `json:"draft"`
	}
	var ids []string
	add := func(n ...named) {
		for _, one := range n {
			ids = append(ids, one.ID, one.Document, one.Draft)
		}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("read the answer: %w", err)
	}
	var asked, got named
	var listed struct {
		Documents []named `json:"documents"`
	}
	for _, read := range []struct {
		data []byte
		into any
	}{{arguments, &asked}, {data, &got}, {data, &listed}} {
		if len(read.data) == 0 {
			continue
		}
		if err := json.Unmarshal(read.data, read.into); err != nil {
			return nil, fmt.Errorf("read the documents of a call: %w", err)
		}
	}
	add(asked, got)
	add(listed.Documents...)
	return ids, nil
}

// markedTasks marks by what the task tools of one call read and write.
// A task is a page of the Cowork, and the mark is on the page.
type markedTasks struct {
	tasktool.Tasks
	service *service
	call    Call
	// limited says the tasks are the organization's, on garam-server.
	limited bool
}

// List implements tasktool.Tasks.
func (t markedTasks) List(ctx context.Context, done bool) (tasktool.List, error) {
	l, err := t.Tasks.List(ctx, done)
	if err != nil {
		return l, err
	}
	ids := make([]string, 0, len(l.Tasks))
	for _, one := range l.Tasks {
		ids = append(ids, one.ID)
	}
	return l, t.service.took(ctx, t.call, t.limited, ids...)
}

// Read implements tasktool.Tasks.
func (t markedTasks) Read(ctx context.Context, id string) (tasktool.Page, error) {
	p, err := t.Tasks.Read(ctx, id)
	if err != nil {
		return p, err
	}
	return p, t.service.took(ctx, t.call, t.limited, p.Task.ID)
}

// Give implements tasktool.Tasks.
func (t markedTasks) Give(ctx context.Context, d tasktool.Draft) (tasktool.Task, error) {
	made, err := t.Tasks.Give(ctx, d)
	return t.wrote(ctx, made, err)
}

// Move implements tasktool.Tasks.
func (t markedTasks) Move(ctx context.Context, id string, d tasktool.MoveDraft) (tasktool.Task, error) {
	moved, err := t.Tasks.Move(ctx, id, d)
	return t.wrote(ctx, moved, err)
}

// Answer implements tasktool.Tasks.
func (t markedTasks) Answer(
	ctx context.Context, id, question string, d tasktool.AnswerDraft,
) (tasktool.Task, error) {
	answered, err := t.Tasks.Answer(ctx, id, question, d)
	return t.wrote(ctx, answered, err)
}

// wrote marks the page of a task that was written, which the answer
// shows.
func (t markedTasks) wrote(ctx context.Context, made tasktool.Task, err error) (tasktool.Task, error) {
	if err != nil {
		return made, err
	}
	if err := t.service.took(ctx, t.call, t.limited, made.ID); err != nil {
		return made, err
	}
	return made, t.service.left(ctx, t.call, made.ID)
}
