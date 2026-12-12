package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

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
}

// documentArgument names the argument that holds the document's
// identifier in each tool that reads or writes one.
var documentArgument = map[string]string{
	bottool.ReadDocument:     "id",
	bottool.ChangeDocument:   "id",
	bottool.SuggestChange:    "id",
	bottool.ReadCanvas:       "id",
	bottool.ExportCanvasPage: "id",
	bottool.ListVersions:     "id",
	bottool.UndoVersion:      "id",
	bottool.WriteDraft:       "document",
}

// Call implements bottool.Service.
func (t recordedTools) Call(ctx context.Context, c bottool.Call) bottool.Answer {
	a := t.Service.Call(ctx, c)
	if a.Failed {
		return a
	}
	if c.Name == bottool.CreateDocument {
		var made struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(a.Structured, &made) != nil || made.ID == "" {
			_ = json.Unmarshal([]byte(a.Text), &made)
		}
		t.material.document(ctx, c.Bot, made.ID)
		return a
	}
	if name, ok := documentArgument[c.Name]; ok {
		var args map[string]any
		if json.Unmarshal(c.Arguments, &args) == nil {
			id, _ := args[name].(string)
			t.material.document(ctx, c.Bot, id)
		}
	}
	return a
}
