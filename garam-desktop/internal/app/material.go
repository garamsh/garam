package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/material"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// lateMaterial is the material.Service of a hub whose parts are made in
// an order that puts the messages before the registrations it reads. A
// service that is not set yet records nothing.
type lateMaterial struct{ material material.Service }

func (l *lateMaterial) message(ctx context.Context, m message.Message) {
	if l.material == nil || m.State != message.StateSent {
		return
	}
	kind := material.KindChat
	if m.Kind == message.KindMail {
		kind = material.KindMail
	}
	if err := l.material.Message(ctx, kind, m.ID, m.Sender, m.Recipient); err != nil {
		// What a bot handled is told on its screen and refuses nothing, so
		// a record that fails leaves the message as sent.
		slog.WarnContext(ctx, "the organization of a message was not recorded", "error", err)
	}
}

// unread logs a tool's answer or arguments that name no document, so the
// document is not recorded and the call stands.
func (l *lateMaterial) unread(ctx context.Context, tool string, err error) {
	slog.ErrorContext(ctx, "the document a tool handled was not recorded", "tool", tool, "error", err)
}

func (l *lateMaterial) document(ctx context.Context, bot, id string) {
	if l.material == nil || id == "" {
		return
	}
	if err := l.material.Document(ctx, bot, id); err != nil {
		slog.WarnContext(ctx, "the organization of a document was not recorded", "error", err)
	}
}

// recordedMessages is the messages' repository that records the
// organization of each message a bot handles: one that is sent, one that
// is released from a hold, and a task's result.
type recordedMessages struct {
	*messagesqlite.Repository
	material *lateMaterial
}

// Add implements message.Repository.
func (r recordedMessages) Add(ctx context.Context, m message.Message, bot string) error {
	if err := r.Repository.Add(ctx, m, bot); err != nil {
		return err
	}
	r.material.message(ctx, m)
	return nil
}

// Release implements message.Repository.
func (r recordedMessages) Release(ctx context.Context, id, bot string) (bool, error) {
	released, err := r.Repository.Release(ctx, id, bot)
	if err != nil || !released {
		return released, err
	}
	m, err := r.Repository.Message(ctx, id)
	if err != nil {
		slog.WarnContext(ctx, "a released message was not read to record its organization", "error", err)
		return released, nil
	}
	r.material.message(ctx, m)
	return released, nil
}

// Finish implements message.Repository.
func (r recordedMessages) Finish(ctx context.Context, id string, state message.TaskState, reply *message.Message) (bool, error) {
	finished, err := r.Repository.Finish(ctx, id, state, reply)
	if err == nil && finished && reply != nil {
		r.material.message(ctx, *reply)
	}
	return finished, err
}

// materialPrincipals tells the records who a participant is: a bot, and
// the organization it is registered with.
type materialPrincipals struct {
	participants participant.Service
	registered   registeredbot.Service
}

var _ material.Principals = materialPrincipals{}

// Standing implements material.Principals.
func (p materialPrincipals) Standing(ctx context.Context, id string) (string, bool, error) {
	one, err := p.participants.Resolve(ctx, id)
	switch {
	case errors.Is(err, participant.ErrUnknown):
		return "", false, nil
	case err != nil:
		return "", false, err
	case one.Kind != participant.KindBot:
		return "", false, nil
	}
	org, _, found, err := p.registered.Standing(ctx, id)
	if err != nil || !found {
		return "", true, err
	}
	return org, true, nil
}

// documentAuthors tells the records who made a document.
type documentAuthors struct{ documents document.Service }

var _ material.Authors = documentAuthors{}

// Author implements material.Authors.
func (a documentAuthors) Author(ctx context.Context, id string) (string, error) {
	d, err := a.documents.Get(ctx, id)
	return d.Author, err
}

// recordedTools is the hub's tools that record the organization of each
// document a bot reads or writes through them.
type recordedTools struct {
	bottool.Service
	material *lateMaterial
	// opens writes a bot's read of another bot's document to that bot's
	// record; nil writes none.
	opens *DocumentOpens
}

// readingTools are the tools that read the content of a document,
// which a bot may not make or change but another bot may open.
var readingTools = map[string]bool{
	bottool.ReadDocument:     true,
	bottool.ReadCanvas:       true,
	bottool.ExportCanvasPage: true,
	bottool.ListVersions:     true,
	bottool.ListSuggestions:  true,
}

// opened writes the open of the document id by bot to the record of the
// bot that made it. A bot the table denies is not refused here: the
// read stood, and the document's own access decided it.
func (t recordedTools) opened(ctx context.Context, bot, id string) {
	if t.opens == nil || id == "" {
		return
	}
	if err := t.opens.Open(ctx, bot, id); err != nil && !errors.Is(err, botaccess.ErrDenied) {
		slog.WarnContext(ctx, "the open of a document was not recorded", "error", err)
	}
}

// documentArgument names the argument that holds the document's
// identifier in each tool that takes the document itself. list_suggestions
// and list_versions answer the content of its suggestions and versions.
var documentArgument = map[string]string{
	bottool.ReadDocument:     "id",
	bottool.ChangeDocument:   "id",
	bottool.SuggestChange:    "id",
	bottool.ListSuggestions:  "id",
	bottool.ReadCanvas:       "id",
	bottool.ExportCanvasPage: "id",
	bottool.ListVersions:     "id",
	bottool.UndoVersion:      "id",
	bottool.WriteDraft:       "document",
}

// documentAnswer names the member of the answer that holds the
// document's identifier in each tool that takes a suggestion's or a
// draft's identifier, or creates the document. list_documents is not
// here: it answers each document's title and description, which is what
// a bot is shown of the documents it may open and not their content.
var documentAnswer = map[string]string{
	bottool.CreateDocument:   "id",
	bottool.ReadDraft:        "document",
	bottool.DecideDraft:      "document",
	bottool.DecideSuggestion: "document",
}

// Call implements bottool.Service.
func (t recordedTools) Call(ctx context.Context, c bottool.Call) bottool.Answer {
	a := t.Service.Call(ctx, c)
	if a.Failed {
		return a
	}
	if name, ok := documentArgument[c.Name]; ok {
		var args map[string]any
		if err := json.Unmarshal(c.Arguments, &args); err != nil {
			t.material.unread(ctx, c.Name, err)
			return a
		}
		id, _ := args[name].(string)
		t.material.document(ctx, c.Bot, id)
		if readingTools[c.Name] {
			t.opened(ctx, c.Bot, id)
		}
		return a
	}
	if name, ok := documentAnswer[c.Name]; ok {
		id, err := answered(a, name)
		if err != nil {
			t.material.unread(ctx, c.Name, err)
			return a
		}
		t.material.document(ctx, c.Bot, id)
	}
	return a
}

// answered reads the string member name of what a tool answered, from
// its structured answer or else its text.
func answered(a bottool.Answer, name string) (string, error) {
	var members map[string]any
	if json.Unmarshal(a.Structured, &members) != nil {
		if err := json.Unmarshal([]byte(a.Text), &members); err != nil {
			return "", fmt.Errorf("the answer is not an object: %w", err)
		}
	}
	id, _ := members[name].(string)
	if id == "" {
		return "", fmt.Errorf("the answer has no %q", name)
	}
	return id, nil
}
