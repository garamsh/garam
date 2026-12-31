package bottool

import (
	"context"

	"github.com/garamsh/garam/bot/api/tasktool"

	"github.com/garamsh/garam/garam-desktop/internal/document"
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
	return p.Nodes.CreateNode(ctx, bot, d)
}

// Change implements Cowork.
func (p PersonalCowork) Change(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error) {
	if _, err := p.Node(ctx, bot, id); err != nil {
		return document.Node{}, err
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

// MemoryHere is an organization's Cowork for a bot whose memory is kept
// on this PC: what reaches the memory goes to Here, and the rest to the
// organization.
type MemoryHere struct {
	Cowork
	Here Cowork
}

var _ Cowork = MemoryHere{}

// Memory implements Cowork.
func (m MemoryHere) Memory(ctx context.Context, bot, parent, query string) ([]document.Node, error) {
	return m.Here.Memory(ctx, bot, parent, query)
}

// MemoryNode implements Cowork.
func (m MemoryHere) MemoryNode(ctx context.Context, bot, id string) (document.Node, error) {
	return m.Here.MemoryNode(ctx, bot, id)
}

// Remember implements Cowork.
func (m MemoryHere) Remember(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error) {
	return m.Here.Remember(ctx, bot, d)
}

// ChangeMemory implements Cowork.
func (m MemoryHere) ChangeMemory(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error) {
	return m.Here.ChangeMemory(ctx, bot, id, c)
}

// Forget implements Cowork.
func (m MemoryHere) Forget(ctx context.Context, bot, id string) error {
	return m.Here.Forget(ctx, bot, id)
}

// PageQuestions implements PageQuestions where the Cowork does: an
// organization's pages ask from the Cowork itself.
func (m MemoryHere) PageQuestions(ctx context.Context, bot, page string) ([]tasktool.Question, error) {
	if pages, ok := m.Cowork.(PageQuestions); ok {
		return pages.PageQuestions(ctx, bot, page)
	}
	return nil, nil
}
