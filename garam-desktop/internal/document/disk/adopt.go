package disk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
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
	forgotten, err := s.forgot(a.ID)
	switch {
	case err != nil:
		return err
	case forgotten:
		return document.ErrForgotten
	case a.Moved:
		// Not held and not deleted here: a file that does not open, or
		// another folder than the one it was written to.
		return document.ErrMissing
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

// forgottenDir holds, under the store's folder, an empty file for each
// page deleted for good here.
const forgottenDir = "forgotten"

// forgottenAt is the file that says id was deleted. It is named by the
// digest, so that no file of the folder is named by a deleted page.
func (s *Store) forgottenAt(id string) string {
	sum := sha256.Sum256([]byte(id))
	return filepath.Join(s.root, forgottenDir, hex.EncodeToString(sum[:]))
}

func (s *Store) keepForgotten(id string) error {
	dir := filepath.Join(s.root, forgottenDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errorx.Wrap(err, "keep that a page was deleted")
	}
	return errorx.Wrap(os.WriteFile(s.forgottenAt(id), nil, 0o600), "keep that a page was deleted")
}

func (s *Store) forgot(id string) (bool, error) {
	_, err := os.Stat(s.forgottenAt(id))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, errorx.Wrap(err, "tell whether a page was deleted")
}

// readopt is AdoptMemory of a page this PC holds already. It is written
// where it says what a says now or said when it was adopted, so that
// what the bot wrote here since stays. Where only the other copy
// changed, this one takes its text and its title.
func (s *Store) readopt(bot string, a document.Adopted, reach string) error {
	cur, err := s.find(a.ID)
	if err != nil {
		return err
	}
	if !document.Within(cur.Path, reach) || cur.Path == reach {
		return document.ErrConflict
	}
	first, err := s.version(a.ID, 1)
	if errors.Is(err, document.ErrUnknownVersion) {
		first = document.NodeVersion{Path: cur.Path, Body: cur.Body}
	} else if err != nil {
		return err
	}
	base := nameOf(a.Name)
	sameBody := cur.Body == a.Body || first.Body == a.Body
	sameName := numbered(cur.Name, base) || numbered(path.Base(first.Path), base)
	switch {
	case sameBody && sameName:
		return nil
	case cur.Version != 1:
		return document.ErrConflict
	}
	if cur.Body != a.Body {
		if cur, err = s.changeNode(bot, cur, document.NodeChange{Body: &a.Body}, reach); err != nil {
			return err
		}
	}
	if sameName {
		return nil
	}
	name, err := s.adoptedName(cur.Parent, a.Name)
	if err != nil {
		return err
	}
	in, err := s.drawerAt(cur.Parent)
	if err != nil {
		return err
	}
	_, err = s.relocate(bot, cur, cur.Parent, name, in, document.VersionMove, nil)
	return err
}

// numbered says name is base, or base numbered as one of several.
func numbered(name, base string) bool {
	rest, ok := strings.CutPrefix(name, base)
	if !ok || rest == "" {
		return ok
	}
	n, ok := strings.CutPrefix(rest, " (")
	if !ok {
		return false
	}
	n, ok = strings.CutSuffix(n, ")")
	_, err := strconv.Atoi(n)
	return ok && err == nil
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

// nameOf is title as the name of a node.
func nameOf(title string) string {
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
	return base
}

// adoptedName is title as the name of a node in the drawer at parent,
// numbered where the drawer holds one of that name.
func (s *Store) adoptedName(parent, title string) (string, error) {
	base := nameOf(title)
	name := base
	for n := 2; ; n++ {
		taken, err := s.taken(parent, name, "")
		if err != nil || !taken {
			return name, err
		}
		name = fmt.Sprintf("%s (%d)", base, n)
	}
}
