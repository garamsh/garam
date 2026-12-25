package disk

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

var _ document.MemoryAdopter = (*Store)(nil)

// AdoptMemory implements document.MemoryAdopter. The page keeps its
// identifier, so writing it again after a stop makes no second one.
func (s *Store) AdoptMemory(_ context.Context, bot string, a document.Adopted) error {
	// The identifier names a file of the store and comes from a server.
	if id, err := uuid.Parse(a.ID); err != nil || id.String() != a.ID {
		return document.ErrUnknownNode
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	reach, err := s.reachOf(bot)
	if err != nil {
		return err
	}
	if _, held := s.pages[a.ID]; held {
		return s.readopt(bot, a, reach)
	}
	parent := s.adoptedInto(a.Under, reach)
	name, err := s.adoptedName(parent, a.Name)
	if err != nil {
		return err
	}
	d := document.NodeDraft{Parent: parent, Name: name, Type: a.Type, Body: &a.Body}
	// A drawer under a drawer of the bot's is past the depth of the tree.
	if parent != reach && d.Type == document.NodeDrawer {
		d.Type = document.NodePage
	}
	_, err = s.createAs(a.ID, bot, d, reach)
	return err
}

// readopt is AdoptMemory of a page this PC holds already. It is written
// where it says what a says now or said when it was adopted, so that
// what the bot wrote here since stays. Where only the other copy
// changed, this one takes it.
func (s *Store) readopt(bot string, a document.Adopted, reach string) error {
	cur, err := s.find(a.ID)
	if err != nil {
		return err
	}
	if !document.Within(cur.Path, reach) || cur.Path == reach {
		return document.ErrConflict
	}
	if cur.Body == a.Body {
		return nil
	}
	first, err := s.version(a.ID, 1)
	if err != nil && !errors.Is(err, document.ErrUnknownVersion) {
		return err
	}
	if err == nil && first.Body == a.Body {
		return nil
	}
	if cur.Version != 1 {
		return document.ErrConflict
	}
	_, err = s.changeNode(bot, cur, document.NodeChange{Body: &a.Body}, reach)
	return err
}

// adoptedInto is the path a page under the drawer id goes to: the bot's
// own where id names no drawer in it.
func (s *Store) adoptedInto(id, reach string) string {
	if id == "" {
		return reach
	}
	n, err := s.find(id)
	if err != nil || n.Type != document.NodeDrawer || !document.Within(n.Path, reach) {
		return reach
	}
	return n.Path
}

// adoptedName is title as the name of a node in the drawer at parent,
// numbered where the drawer holds one of that name.
func (s *Store) adoptedName(parent, title string) (string, error) {
	// Room for the number.
	const most = document.MaxNameRunes - 8
	base := strings.Map(func(r rune) rune {
		if r == '/' || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(title, ""))
	base = strings.TrimLeft(strings.TrimSpace(base), ". ")
	if r := []rune(base); len(r) > most {
		base = strings.TrimSpace(string(r[:most]))
	}
	if _, err := document.NodeName(base); err != nil {
		base = "page"
	}
	name := base
	for n := 2; ; n++ {
		taken, err := s.taken(parent, name, "")
		if err != nil || !taken {
			return name, err
		}
		name = fmt.Sprintf("%s (%d)", base, n)
	}
}
