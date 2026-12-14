package disk

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// The bots' memory on this PC (ADR-0295): each bot keeps its own drawer
// under it, made the first time it is reached, and a call for a bot
// reaches that drawer and nothing else of the memory.

// memoryOf answers the path of the bot's own drawer, refusing a bot
// whose identifier is no name.
func memoryOf(bot string) (string, error) {
	if name, err := document.NodeName(bot); err != nil || name != bot {
		return "", document.ErrPath
	}
	return document.MemoryOf(bot), nil
}

// ensureMemory makes the bot's own drawer at reach where it is not yet.
func (s *Store) ensureMemory(bot, reach string) error {
	if _, err := s.drawerAt(reach); err == nil {
		return nil
	}
	at := s.now().UTC()
	dr := document.DefaultDrawer()
	n := document.Node{
		ID: uuid.NewString(), Path: reach, Parent: document.MemoryPath, Name: bot, Type: document.NodeDrawer,
		Properties: document.Properties{}, Drawer: &dr, Author: bot, Editor: bot, Version: 1, CreatedAt: at, ChangedAt: at,
	}
	if err := s.write(n); err != nil {
		return err
	}
	if err := s.keepVersion(n, document.VersionCreate); err != nil {
		return err
	}
	s.index[n.ID] = reach
	return nil
}

// reachOf answers the bot's own drawer, made where it is not yet.
func (s *Store) reachOf(bot string) (string, error) {
	reach, err := memoryOf(bot)
	if err != nil {
		return "", err
	}
	return reach, s.ensureMemory(bot, reach)
}

// inMemory is the path p of the bot's memory, empty for its drawer, as
// a path of the tree.
func inMemory(reach, p string) (string, error) {
	p, err := document.CleanPath(p)
	if err != nil || p == "" {
		return reach, err
	}
	return document.Join(reach, p), nil
}

// Memory implements document.MemoryStore.
func (s *Store) Memory(_ context.Context, bot, parent, query string) ([]document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reach, err := s.reachOf(bot)
	if err != nil {
		return nil, err
	}
	at, err := inMemory(reach, parent)
	if err != nil {
		return nil, err
	}
	if _, err := s.drawerAt(at); err != nil {
		return nil, err
	}
	if query == "" {
		out, err := s.children(at)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i].Body = ""
		}
		slices.SortFunc(out, func(a, b document.Node) int { return strings.Compare(a.Name, b.Name) })
		return out, nil
	}
	if query, err = document.Query(query); err != nil {
		return nil, err
	}
	return s.search(at, query)
}

// MemoryNode implements document.MemoryStore.
func (s *Store) MemoryNode(_ context.Context, bot, id string) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.memoryNode(bot, id)
}

func (s *Store) memoryNode(bot, id string) (document.Node, error) {
	reach, err := memoryOf(bot)
	if err != nil {
		return document.Node{}, err
	}
	n, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	if !document.Within(n.Path, reach) {
		return document.Node{}, document.ErrUnknownNode
	}
	return n, nil
}

// Remember implements document.MemoryStore.
func (s *Store) Remember(_ context.Context, bot string, d document.NodeDraft) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reach, err := s.reachOf(bot)
	if err != nil {
		return document.Node{}, err
	}
	if d.Parent, err = inMemory(reach, d.Parent); err != nil {
		return document.Node{}, err
	}
	return s.create(bot, d, reach)
}

// ChangeMemory implements document.MemoryStore.
func (s *Store) ChangeMemory(_ context.Context, bot, id string, c document.NodeChange) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.memoryNode(bot, id); err != nil {
		return document.Node{}, err
	}
	return s.change(bot, id, c, document.MemoryOf(bot))
}

// Forget implements document.MemoryStore: the node's files, what it
// holds and the history of each go.
func (s *Store) Forget(_ context.Context, bot, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.memoryNode(bot, id)
	if err != nil {
		return err
	}
	if cur.Path == document.MemoryOf(bot) {
		return document.ErrReserved
	}
	return s.remove(cur)
}

// remove deletes cur, what it holds and the history of each.
func (s *Store) remove(cur document.Node) error {
	ids := []string{cur.ID}
	if cur.Type == document.NodeDrawer {
		if err := s.walk(cur.Path, func(n document.Node) error { ids = append(ids, n.ID); return nil }); err != nil {
			return err
		}
	}
	if err := os.Remove(s.file(cur.Path)); err != nil {
		return errorx.Wrap(err, "delete a node")
	}
	if err := os.RemoveAll(s.place(cur.Path)); err != nil {
		return errorx.Wrap(err, "delete a node")
	}
	for _, gone := range ids {
		if err := os.RemoveAll(filepath.Join(s.root, historyDir, gone)); err != nil {
			return errorx.Wrap(err, "delete a node's history")
		}
		delete(s.index, gone)
	}
	return nil
}

// Backlinks implements document.NodeStore.
func (s *Store) Backlinks(_ context.Context, id string) ([]document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.find(id); err != nil {
		return nil, err
	}
	target := document.LinkTarget(id)
	out := []document.Node{}
	err := s.walk("", func(n document.Node) error {
		if n.Reserved != "" || n.ID == id || document.InTrash(n.Path) || document.InMemory(n.Path) {
			return nil
		}
		if strings.Contains(n.Body, target) {
			n.Body = ""
			out = append(out, n)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b document.Node) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}
