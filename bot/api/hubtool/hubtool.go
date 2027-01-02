// Package hubtool is the tools a bot is served beside its tasks: messages, whom it can write to, the
// skills of its organization, the pages of the Cowork, what is said about them, and the bot's memory (garam ADR-0389, ADR-0396), and the question it asks its person (ADR-0432). It holds their names, their input schemas, what a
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
	Skills   Skills
	Cowork   Cowork
	Comments Comments
	Asks     Asks
	Notices  Notices
	Finder   SkillFinder
	Email    Email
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
	// StatusOnly says the message only tells where things stand and asks
	// for nothing, so a hub that wakes for mail wakes nobody for it.
	StatusOnly bool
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
	// Team is set on mail of a team's: one written to it, or its answer to the bot.
	Team *MailTeam
}

// MailTeam is the team a mail is of.
type MailTeam struct {
	ID, Name string
	State    TeamMailState
	// HeldBy is who took a mail that is held, nil where the bot may not be told, and HeldAt when.
	HeldBy *ContactName
	HeldAt time.Time
}

// TeamMailState is where a mail of a team stands to the bot.
type TeamMailState string

// The states of a team's mail. The first three are of mail written to a team the bot receives for.
const (
	// TeamMailWaits is one nobody has taken.
	TeamMailWaits TeamMailState = "waits"
	// TeamMailYours is one the bot took.
	TeamMailYours TeamMailState = "yours"
	// TeamMailHeld is one another took and answers.
	TeamMailHeld TeamMailState = "held"
	// TeamMailAnswer is a team's answer to what the bot wrote it.
	TeamMailAnswer TeamMailState = "answer"
	// TeamMailClosed is garam's word that the team was deleted, which takes no answer.
	TeamMailClosed TeamMailState = "closed"
)

// received says whether it was written to a team the bot receives for.
func (t *MailTeam) received() bool {
	return t != nil && t.State != TeamMailAnswer && t.State != TeamMailClosed
}

// OrgMail is a mail of an organization's in the JSON of garam's mail routes, whose bot is the one at this end
// and Person whoever is at the other.
type OrgMail struct {
	ID        string    `json:"id"`
	Bot       string    `json:"bot"`
	Person    string    `json:"person"`
	Body      string    `json:"body"`
	InReplyTo string    `json:"inReplyTo"`
	CreatedAt time.Time `json:"createdAt"`
	Standing  string    `json:"standing"`
	Team      *struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Side    string `json:"side"`
		ByGaram bool   `json:"byGaram"`
	} `json:"team"`
	Holder *ContactName `json:"holder"`
	HeldAt *time.Time   `json:"heldAt"`
}

// Mail is m as the bot it is listed to has it.
func (m OrgMail) Mail() Mail {
	out := Mail{ID: m.ID, From: m.Person, ReplyTo: m.InReplyTo, Standing: m.Standing, SentAt: m.CreatedAt, Body: m.Body}
	if m.Team == nil {
		return out
	}
	out.Team = &MailTeam{ID: m.Team.ID, Name: m.Team.Name, State: TeamMailWaits}
	switch {
	case m.Team.Side != "to" && m.Team.ByGaram:
		out.Team.State = TeamMailClosed
	case m.Team.Side != "to":
		out.Team.State = TeamMailAnswer
	case m.HeldAt != nil:
		out.Team.State, out.Team.HeldBy, out.Team.HeldAt = TeamMailHeld, m.Holder, *m.HeldAt
		if m.Holder != nil && isSelf(m.Bot, m.Holder.ID) {
			out.Team.State = TeamMailYours
		}
	}
	return out
}

// Writer is who an answer to m goes to: the team where m is one's answer.
func (m Mail) Writer() string {
	if m.Team != nil && !m.Team.received() {
		return m.Team.ID
	}
	return m.From
}

// Received answers those of listed that were written to a team the bot receives for.
func Received(listed []OrgMail) []Mail {
	out := []Mail{}
	for _, one := range listed {
		if m := one.Mail(); m.Team.received() {
			out = append(out, m)
		}
	}
	return out
}

// Messages is the messages of one bot.
type Messages interface {
	Send(ctx context.Context, m Message) (Sent, error)
	// Inbox answers the bot's mail, the oldest first, and whether there is more than it read.
	Inbox(ctx context.Context) ([]Mail, bool, error)
	// TeamMail answers what was written to the teams the bot receives for and nobody has answered, the oldest
	// first, and whether there may be more than it read. Reading one marks nothing: it is taken by answering it.
	TeamMail(ctx context.Context) ([]Mail, bool, error)
	// MarkRead marks the mail id, which the bot is about to be answered with. A place that cannot tell whether an
	// answer arrived marks it at the bot's next call, and lists it until then.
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
	case name == MarkNoticesRead && p.Notices != nil:
		return markRead(ctx, p.Notices, arguments)
	case name == MarkNoticesRead:
		return Answer{}, errNoNotices
	case IsMessage(name) && p.Messages != nil:
		return callMessages(ctx, p, name, arguments)
	case IsContact(name) && p.Contacts != nil:
		return callContacts(ctx, p.Contacts, name, arguments)
	case IsSkill(name) && p.Skills != nil:
		return callSkills(ctx, p.Skills, name, arguments)
	case IsCowork(name) && p.Cowork != nil:
		return coworkCall{p.Cowork, arguments}.do(ctx, name)
	case IsComment(name) && p.Comments != nil:
		return commentCall{p.Comments, arguments}.do(ctx, name)
	case IsAsk(name) && p.Asks != nil:
		return callAsk(ctx, p.Asks, arguments)
	case IsFind(name) && p.Finder != nil:
		return callFind(ctx, p.Finder, arguments)
	case IsEmail(name) && p.Email != nil:
		return callEmail(ctx, p.Email, name, arguments)
	case IsMessage(name):
		return Answer{}, errNoMessages
	case IsContact(name):
		return Answer{}, errNoContacts
	case IsSkill(name):
		return Answer{}, errNoSkills
	case IsAsk(name):
		return Answer{}, errNoAsks
	case IsFind(name):
		return Answer{}, errNoFinding
	case IsEmail(name):
		return Answer{}, errNoEmail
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
