// Package bottool owns the tools the hub serves a bot: sending chat and
// mail, reading its inbox, listing whom it can address, and listing,
// reading, creating and changing documents (ADR-0219 decisions 8 to 10
// and 18). It dispatches each call to the domains as the bot
// that made it, from the task it has in hand, and knows no transport:
// bottool/daemon carries the calls over interface 12.
package bottool

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Entry is the name of the tools entry a bot declares for the hub's
// tools, the one tool server a bot of the desktop declares.
const Entry = "hub"

// Tool is one tool the hub serves, as a bot's model reads it.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the call's arguments, an object.
	Schema json.RawMessage
}

// Call is one call a bot made. Bot and Task are what the daemon knows
// of it, never what the bot names.
type Call struct {
	Bot string
	// Task is the identifier of the message the bot's task in hand
	// handles.
	Task      string
	Name      string
	Arguments json.RawMessage
}

// Answer is what a call is answered. A failed one tells the bot why,
// which its model reads.
type Answer struct {
	Text string
	// Structured is the answer as an object, where it is one.
	Structured json.RawMessage
	Failed     bool
}

// Service is the hub's tools.
type Service interface {
	// Tools answers the tools the hub serves.
	Tools() []Tool
	// Call answers c. What it cannot do is a failed answer, never an
	// error: the call ends, and not the task.
	Call(ctx context.Context, c Call) Answer
}

// Messages is what the tools do with messages. message.Service is it.
type Messages interface {
	Send(ctx context.Context, d message.Draft) (message.Message, error)
	Inbox(ctx context.Context, participant string) ([]message.Mail, error)
	MarkRead(ctx context.Context, participant, id string) error
}

// Participants is who a bot can address. participant.Service is it.
type Participants interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// Documents is what the tools do with documents. document.Service is
// it.
type Documents interface {
	List(ctx context.Context) ([]document.Summary, error)
	Get(ctx context.Context, id string) (document.Document, error)
	Create(ctx context.Context, author string, d document.Draft) (document.Document, error)
	Change(ctx context.Context, editor, id string, d document.Draft) (document.Document, error)
}

type service struct {
	messages     Messages
	participants Participants
	documents    Documents
}

// NewService returns the tools over messages, participants and
// documents.
func NewService(messages Messages, participants Participants, documents Documents) Service {
	return &service{messages: messages, participants: participants, documents: documents}
}
