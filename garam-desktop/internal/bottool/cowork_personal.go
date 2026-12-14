package bottool

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// PersonalCowork is the owner's personal Cowork on this PC as a bot of
// the owner's works in it (ADR-0295): it reads and writes the tree as
// itself and its own drawer of the bots' memory, and no other bot's.
type PersonalCowork struct {
	Nodes document.NodeStore
}

var _ Cowork = PersonalCowork{}

// visible refuses, as unknown, a node of the bots' memory, which the
// memory's own calls reach.
func visible(n document.Node, err error) (document.Node, error) {
	if err != nil {
		return document.Node{}, err
	}
	if n.Reserved == "" && document.InMemory(n.Path) {
		return document.Node{}, document.ErrUnknownNode
	}
	return n, nil
}

// Self implements Cowork: a personal Cowork names a participant by its
// identifier.
func (p PersonalCowork) Self(_ context.Context, bot string) (string, error) { return bot, nil }

// Children implements Cowork.
func (p PersonalCowork) Children(ctx context.Context, _, parent string) ([]document.Node, error) {
	if document.InMemory(parent) {
		return nil, document.ErrUnknownPath
	}
	return p.Nodes.Children(ctx, parent)
}

// Node implements Cowork.
func (p PersonalCowork) Node(ctx context.Context, _, id string) (document.Node, error) {
	return visible(p.Nodes.Node(ctx, id))
}

// Search implements Cowork.
func (p PersonalCowork) Search(ctx context.Context, _, under, query string) ([]document.Node, error) {
	if document.InMemory(under) {
		return nil, document.ErrUnknownPath
	}
	return p.Nodes.Search(ctx, under, query)
}

// Backlinks implements Cowork.
func (p PersonalCowork) Backlinks(ctx context.Context, bot, id string) ([]document.Node, error) {
	if _, err := p.Node(ctx, bot, id); err != nil {
		return nil, err
	}
	return p.Nodes.Backlinks(ctx, id)
}

// Create implements Cowork.
func (p PersonalCowork) Create(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error) {
	if d.Type == document.NodeTodo {
		d.Todo = ownerAccountable(d.Todo)
	}
	return p.Nodes.CreateNode(ctx, bot, d)
}

// ownerAccountable makes the owner, the one person of a personal space,
// the one who answers for a to-do a bot writes naming no one, since a
// bot never does (ADR-0294, ADR-0295).
func ownerAccountable(t *document.Todo) *document.Todo {
	out := document.Todo{}
	if t != nil {
		out = *t
	}
	if out.Accountable == "" {
		out.Accountable = participant.OwnerID
	}
	return &out
}

// Change implements Cowork.
func (p PersonalCowork) Change(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error) {
	if _, err := p.Node(ctx, bot, id); err != nil {
		return document.Node{}, err
	}
	if c.Todo != nil {
		c.Todo = ownerAccountable(c.Todo)
	}
	return p.Nodes.ChangeNode(ctx, bot, id, c)
}

// Memory implements Cowork.
func (p PersonalCowork) Memory(ctx context.Context, bot, parent, query string) ([]document.Node, error) {
	return p.Nodes.Memory(ctx, bot, parent, query)
}

// MemoryNode implements Cowork.
func (p PersonalCowork) MemoryNode(ctx context.Context, bot, id string) (document.Node, error) {
	return p.Nodes.MemoryNode(ctx, bot, id)
}

// Remember implements Cowork.
func (p PersonalCowork) Remember(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error) {
	return p.Nodes.Remember(ctx, bot, d)
}

// ChangeMemory implements Cowork.
func (p PersonalCowork) ChangeMemory(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error) {
	return p.Nodes.ChangeMemory(ctx, bot, id, c)
}

// Forget implements Cowork.
func (p PersonalCowork) Forget(ctx context.Context, bot, id string) error {
	return p.Nodes.Forget(ctx, bot, id)
}

// Chatter sends the chat that wakes a bot. message.Service is it.
type Chatter interface {
	Send(ctx context.Context, d message.Draft) (message.Message, error)
}

// WakeText is what the chat that wakes a bot a node of the personal
// Cowork calls on says, naming the node so its tools read it.
func WakeText(n document.Node, why document.WakeReason) string {
	switch why {
	case document.WakeMentioned:
		return fmt.Sprintf("You are mentioned in %q (%s), Cowork node %s.", n.Name, n.Path, n.ID)
	case document.WakeStarts:
		return fmt.Sprintf("The meeting %q (%s), Cowork node %s, starts now.", n.Name, n.Path, n.ID)
	}
	return fmt.Sprintf("The %s %q (%s), Cowork node %s, names you.", n.Type, n.Name, n.Path, n.ID)
}

// WakePersonal chats, from from and in its task, to each bot of this PC
// that wakes calls on, other than from, and answers those it woke. A
// chat the rules refuse or hold wakes nobody now, and the write stands
// (ADR-0295): the bot finds the node when it next looks.
func WakePersonal(
	ctx context.Context, chats Chatter, participants Participants, from, task string, n document.Node, wakes []document.Wake,
) []string {
	if len(wakes) == 0 {
		return nil
	}
	all, err := participants.List(ctx)
	if err != nil {
		slog.WarnContext(ctx, "the bots a Cowork node calls on are unread", "node", n.ID, "error", err)
		return nil
	}
	var woke []string
	for _, w := range wakes {
		if w.Who == from || !slices.ContainsFunc(all, func(p participant.Participant) bool {
			return p.ID == w.Who && p.Kind == participant.KindBot
		}) {
			continue
		}
		m, err := chats.Send(ctx, message.Draft{
			Kind: message.KindChat, Sender: from, Recipient: w.Who, Body: WakeText(n, w.Reason), Task: task,
		})
		if err != nil {
			slog.WarnContext(ctx, "a bot a Cowork node calls on was not woken", "node", n.ID, "bot", w.Who, "error", err)
			continue
		}
		if m.State == message.StateSent {
			woke = append(woke, w.Who)
		}
	}
	return woke
}
