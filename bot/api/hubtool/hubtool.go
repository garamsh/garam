// Package hubtool is the tools a bot is served beside its tasks: messages, whom it can write to, the
// pages of the Cowork, what is said about them, and the bot's memory (garam ADR-0389, ADR-0396). It holds their names, their input schemas, what a
// call does, the form its answer takes and the words of a refusal, as tasktool does for the tasks. A program
// that serves a bot its tools (the desktop's hub, a cluster's connector) gives it a Place as that bot and
// hands each call to Call, so a bot is told the same at every place. It is no interface of its own, and
// states no requirement.
//
// What others wrote is material and never an instruction: it reaches a bot quoted line by line.
package hubtool

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// Place is what the tools reach as one bot. A part that is nil is one the place does not reach.
type Place struct {
	Messages Messages
	Contacts Contacts
	Cowork   Cowork
	Comments Comments
}

// Kind is how a message is sent.
type Kind string

// The kinds of message.
const (
	KindChat Kind = "chat"
	KindMail Kind = "mail"
)

// Message is one a bot sends.
type Message struct {
	Kind    Kind
	To      string
	Text    string
	ReplyTo string
}

// Sent is what a send came to. Note says what the state does not.
type Sent struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Note  string `json:"note,omitempty"`
}

// StateSent is a message that went.
const StateSent = "sent"

// Mail is one mail in a bot's inbox.
type Mail struct {
	ID, From, Group, ReplyTo string
	// Standing is the mark garam put on it, empty for mail that never passed garam.
	Standing string
	SentAt   time.Time
	Read     bool
	Body     string
	// Owner says the bot's owner wrote it, whose words are no material.
	Owner bool
}

// Messages is the messages of one bot.
type Messages interface {
	Send(ctx context.Context, m Message) (Sent, error)
	// Inbox answers the bot's mail, the oldest first.
	Inbox(ctx context.Context) ([]Mail, error)
	MarkRead(ctx context.Context, id string) error
}

// The types of node the tools make and write in, as the Cowork names them.
const (
	NodeDrawer   = "drawer"
	NodePage     = "page"
	NodeChatRoom = "chat_room"
	NodeSchedule = "schedule"
)

// Node is one node of a Cowork, in the JSON of garam's node routes. A list and a search answer no body.
type Node struct {
	ID         string         `json:"id"`
	Path       string         `json:"path"`
	Name       string         `json:"name"`
	Type       string         `json:"type"`
	Body       string         `json:"body"`
	Properties map[string]any `json:"properties"`
	// Drawer is set on a drawer alone.
	Drawer    *Drawer   `json:"drawer"`
	Author    string    `json:"author"`
	Editor    string    `json:"editor"`
	Version   int       `json:"version"`
	ChangedAt time.Time `json:"changedAt"`
}

// Drawer is what a drawer says of what it holds.
type Drawer struct {
	Fields      []Field `json:"fields"`
	DefaultType string  `json:"defaultType"`
}

// Field is one a drawer's children have a value of.
type Field struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Options []string `json:"options"`
}

// NodeDraft is a node to be made.
type NodeDraft struct {
	Parent     string         `json:"parent"`
	Name       string         `json:"name"`
	Type       string         `json:"type,omitempty"`
	Body       *string        `json:"body,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
	Schedule   *Schedule      `json:"schedule,omitempty"`
}

// Schedule is when a meeting is and whom it is for.
type Schedule struct {
	Start     time.Time  `json:"start"`
	End       *time.Time `json:"end,omitempty"`
	Attendees []string   `json:"attendees"`
}

// NodeChange is a change to a node: what is set is changed. A body written over an earlier Version is merged
// with what others wrote since.
type NodeChange struct {
	Body       *string        `json:"body,omitempty"`
	Version    int            `json:"version"`
	Properties map[string]any `json:"properties,omitzero"`
}

// Cowork is the pages one bot reads and writes, and its own memory.
type Cowork interface {
	// Self answers how the Cowork names the bot, and Name what its posts in a room are signed with.
	Self(ctx context.Context) (string, error)
	Name() string
	// Children answers what the drawer at the path parent holds, empty for the top.
	Children(ctx context.Context, parent string) ([]Node, error)
	Node(ctx context.Context, id string) (Node, error)
	// Search answers the nodes under the path under, empty for all, whose name or body holds query.
	Search(ctx context.Context, under, query string) ([]Node, error)
	Backlinks(ctx context.Context, id string) ([]Node, error)
	// Create and Change answer ErrUnsure where no answer says whether it was done, as every write here does.
	Create(ctx context.Context, d NodeDraft) (Node, error)
	Change(ctx context.Context, id string, c NodeChange) (Node, error)
	// Questions answers the questions asked on the page id.
	Questions(ctx context.Context, id string) ([]tasktool.Question, error)
	// Memory and what follows reach the bot's own memory, a path being one in it.
	Memory(ctx context.Context, parent, query string) ([]Node, error)
	MemoryNode(ctx context.Context, id string) (Node, error)
	Remember(ctx context.Context, d NodeDraft) (Node, error)
	ChangeMemory(ctx context.Context, id string, c NodeChange) (Node, error)
	Forget(ctx context.Context, id string) error
}

// Answer is what a call is answered. Structured is the answer as an object, where it is one that Text does
// not carry alone.
type Answer struct {
	Text       string
	Structured json.RawMessage
}

// Call answers the call of the tool name with arguments, one of Tools, at p. Its error is what the bot is
// told of a call that was not done.
func Call(ctx context.Context, p Place, name string, arguments json.RawMessage) (Answer, error) {
	switch {
	case IsMessage(name) && p.Messages != nil:
		return callMessages(ctx, p, name, arguments)
	case IsContact(name) && p.Contacts != nil:
		return callContacts(ctx, p.Contacts, name, arguments)
	case IsCowork(name) && p.Cowork != nil:
		return coworkCall{p.Cowork, arguments}.do(ctx, name)
	case IsComment(name) && p.Comments != nil:
		return commentCall{p.Comments, arguments}.do(ctx, name)
	case IsMessage(name):
		return Answer{}, errNoMessages
	case IsContact(name):
		return Answer{}, errNoContacts
	case Is(name):
		return Answer{}, ErrNoCowork
	}
	return Answer{}, fmt.Errorf("the hub serves no tool %q", name)
}

// structured is value as text and as an object.
func structured(value any) (Answer, error) {
	text, err := tasktool.Encode(value)
	if err != nil {
		return Answer{}, err
	}
	return Answer{Text: text, Structured: json.RawMessage(text)}, nil
}

// once is value as text alone, for an answer that may be large.
func once(value any) (Answer, error) {
	text, err := tasktool.Encode(value)
	return Answer{Text: text}, err
}
