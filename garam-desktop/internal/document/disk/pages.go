package disk

import (
	"context"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
)

// The reads in this file address a page by its ID and answer it as a
// page, so a consumer holds nothing of a path. They sit beside the node
// reads, which stay until the last consumer is off them (ADR-0371).

// Readable answers the page id, and whether it is a plain page outside
// the trash and the bots' memory: what a person's question is handed to
// a bot as a file. None is ErrUnknownNode.
func (s *Store) Readable(_ context.Context, id string) (page.Page, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return page.Page{}, false, err
	}
	p, ok := s.pages[id]
	if !ok || !nodeNamed(p) {
		return page.Page{}, false, document.ErrUnknownNode
	}
	n := s.nodeOf(p)
	plain := n.Type == document.NodePage && !document.InTrash(n.Path) && !document.InMemory(n.Path)
	return p, plain, nil
}

// Meeting is a schedule that starts at a time and the bots and people
// it calls on, as the page id says it.
type Meeting struct {
	ID     string
	Title  string
	Path   string
	Starts time.Time
	// Calls are who the meeting names, sorted.
	Calls []string
	// Author made the page and Editor changed it last, both as the
	// store kept them.
	Author, Editor string
}

// Meetings answers every meeting outside the trash and the bots'
// memory that starts, by the schedule it keeps or the earliest time of
// day among its values.
func (s *Store) Meetings(_ context.Context) ([]Meeting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vault.Locked() != nil {
		return nil, nil
	}
	var out []Meeting
	err := s.walk("", func(n document.Node) error {
		if n.Reserved != "" || document.InTrash(n.Path) || document.InMemory(n.Path) {
			return nil
		}
		at, ok := document.Starts(n)
		if !ok {
			return nil
		}
		out = append(out, Meeting{
			ID: n.ID, Title: n.Name, Path: n.Path, Starts: at, Calls: document.CalledOn(n),
			Author: n.Author, Editor: n.Editor,
		})
		return nil
	})
	slices.SortFunc(out, func(a, b Meeting) int { return a.Starts.Compare(b.Starts) })
	return out, err
}

// KeepUnder keeps n as Keep does, in the page parentID, the top where
// it is empty, rather than in the drawer at n.Parent. A parent that is
// not here is ErrUnknownNode.
func (s *Store) KeepUnder(parentID string, n document.Node, history []document.NodeVersion) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Node{}, err
	}
	if parentID != "" {
		if p, ok := s.pages[parentID]; !ok || !nodeNamed(p) {
			return document.Node{}, document.ErrUnknownNode
		}
	}
	n.Parent = s.pathOf(parentID)
	return s.keep(n, history)
}
