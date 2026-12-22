package disk

import (
	"strconv"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// Keep keeps n, a node made before this Cowork held it (ADR-0300), with
// its ID, its author, its times and versions, its history, the first
// first. It goes in the drawer at n.Parent under n.Name, or under the
// lowest " (n)" free there, cut to fit a name; a drawer below the
// deepest a drawer goes is refused. A node whose ID the Cowork holds
// already is answered as it is, so a move cut short is run again. It
// answers the node as kept.
func (s *Store) Keep(n document.Node, history []document.NodeVersion) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Node{}, err
	}
	return s.keep(n, history)
}

func (s *Store) keep(n document.Node, history []document.NodeVersion) (document.Node, error) {
	if _, ok := s.pages[n.ID]; ok {
		return s.find(n.ID)
	}
	if _, err := s.drawerAt(n.Parent); err != nil {
		return document.Node{}, err
	}
	name, err := s.freeKeptName(n.Parent, n.Name)
	if err != nil {
		return document.Node{}, err
	}
	n.Name, n.Path = name, document.Join(n.Parent, name)
	if n.Type == document.NodeDrawer {
		if err := document.CheckDrawerDepth(n.Path, 0); err != nil {
			return document.Node{}, err
		}
	}
	if n.Properties == nil {
		n.Properties = document.Properties{}
	}
	for _, v := range history {
		at := n
		at.Version, at.Body, at.Editor, at.ChangedAt = v.Version, v.Body, v.Editor, v.At
		if err := s.keepVersion(at, v.Kind); err != nil {
			return document.Node{}, err
		}
	}
	if err := s.write(n); err != nil {
		return document.Node{}, err
	}
	return n, nil
}

// freeKeptName is name, or name cut so the lowest " (n)" the drawer at
// parent has room for fits a name.
func (s *Store) freeKeptName(parent, name string) (string, error) {
	for i := 1; ; i++ {
		try := name
		if i > 1 {
			suffix := " (" + strconv.Itoa(i) + ")"
			try = document.CutName(name, document.MaxNameRunes-len(suffix)) + suffix
		}
		taken, err := s.taken(parent, try, "")
		if err != nil || !taken {
			return try, err
		}
	}
}
