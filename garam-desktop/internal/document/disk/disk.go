// Package disk keeps a personal space's Cowork on this PC as sealed
// files named by page ID (ADR-0371), on the page model of lib/cowork.
// The node API the rest of the app still speaks (ADR-0290's
// document.NodeStore) is a projection of those pages: a node's path is
// the titles from the top, a drawer is a page that has a sheet, and a
// schedule or a to-do is a page that has the built-in values of one.
//
// Every page is sealed under a key made from a space key that the
// operating system's keychain holds; no file names or holds a title, a
// body, a value or a link in the clear. The pages are opened into memory
// when the store opens, as the platform opens them, and what a call
// finds it finds there.
package disk

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	syncatomic "sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/cowork"
)

// garamAuthor writes the reserved pages.
const garamAuthor = "garam"

// Store keeps one personal Cowork under its root. One store writes it:
// its methods are serialized.
type Store struct {
	root  string
	now   func() time.Time
	vault *page.Vault
	// unlink removes a file of the earlier release's tree; os.Remove
	// outside a test.
	unlink  func(string) error
	damaged error
	// left is what was said of the organizations' unsent records while
	// the Cowork was locked.
	left leftAccount

	mu    sync.Mutex
	pages map[string]page.Page
	// kids are the IDs of the pages in each page by its ID, the top by
	// "", read from pages and made again after a change.
	kids map[string][]string
	// said is what was read of the pages' comments, by page ID, nil for
	// a page with none.
	said map[string]*conversations
	// writes are who wrote each page's versions, by page ID, read again
	// once the page has another version.
	writes map[string]versionWrites
	// purging is told of the pages a delete for good is about to take.
	purging func(ctx context.Context, ids []string) error
	// personal keeps the personal space's tasks and the list of the
	// pages moved to them.
	personal *personaltask.Store
	// tasksMoved says a move to the records has run through.
	tasksMoved syncatomic.Bool
	// between, where set, runs between two batches of a move: a test's
	// way to write a page there.
	between func()
	// free answers the bytes the disk holding a folder has room for.
	free func(dir string) (uint64, error)

	// upMu guards uploads, the files on their way in, by upload ID. They
	// last as long as the store: none survives a restart.
	upMu    sync.Mutex
	uploads map[string]*upload
}

var _ document.NodeStore = (*Store)(nil)

// Root is the folder a personal Cowork is kept in: cowork beside the
// hub's database, whose path is hubPath.
func Root(hubPath string) string {
	return filepath.Join(filepath.Dir(hubPath), "cowork")
}

// Open opens the Cowork kept under root, sealed by the key ring holds.
// Where an earlier release left its markdown tree there, it is reshaped
// into pages and sealed first, once, and the old files go. Where ring
// answers no key, the store is locked until Unlock: it holds no page
// and refuses every write, and no file is read or written (see
// page.Open).
func Open(ctx context.Context, root string, ring secret.Keyring, now func() time.Time) (*Store, error) {
	return open(ctx, root, ring, now, nil)
}

// open is Open with a step run on the store before the earlier release's
// tree is reshaped: a test's way in to stop that partway.
func open(ctx context.Context, root string, ring secret.Keyring, now func() time.Time, before func(*Store)) (*Store, error) {
	vault, err := page.Open(ctx, root, ring)
	if err != nil {
		return nil, err
	}
	s := &Store{
		root: root, now: now, vault: vault, unlink: os.Remove,
		writes: map[string]versionWrites{}, pages: map[string]page.Page{}, said: map[string]*conversations{},
		free: freeBytes, uploads: map[string]*upload{},
	}
	s.personal = personaltask.New(vault, now)
	if before != nil {
		before(s)
	}
	if vault.Locked() != nil {
		return s, nil
	}
	if err := s.loadCowork(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// loadCowork opens the pages of an open Vault into memory, the earlier
// release's tree reshaped first and the reserved pages made.
func (s *Store) loadCowork(ctx context.Context) error {
	if err := s.reshape(ctx); err != nil {
		return err
	}
	all, err := s.vault.All()
	if err != nil && len(all) == 0 {
		// Nothing opens: the key is not this Cowork's, not one file's fault.
		return err
	}
	s.damaged = err
	if err != nil {
		slog.WarnContext(ctx, "some files of the personal Cowork do not open and are left out", "error", err)
	}
	for _, p := range all {
		s.pages[p.ID] = p
	}
	if err := s.sweepPieces(ctx); err != nil {
		slog.WarnContext(ctx, "pieces no file uses were not all removed", "error", err)
	}
	for _, r := range []struct{ name, reserved string }{{document.MemoryPath, "memory"}, {document.TrashPath, "trash"}} {
		if s.reservedID(r.reserved) != "" {
			continue
		}
		at := s.now().UTC()
		p := page.Page{
			ID: uuid.NewString(), Kind: cowork.PageKindPage, Reserved: r.reserved, Title: r.name,
			Properties: map[cowork.PropertyID]json.RawMessage{}, Sheet: ptr(cowork.NewSheet()),
			Author: garamAuthor, Editor: garamAuthor, Version: 1, CreatedAt: at, ChangedAt: at,
		}
		if err := s.put(p); err != nil {
			return err
		}
	}
	return nil
}

// Unlock asks the keychain for the key of a locked store again, and
// where it answers opens what is on the disk. An open store is left as
// it is. The store is not held while the keychain waits for its owner,
// so its reads answer that it is locked meanwhile.
func (s *Store) Unlock(ctx context.Context) error {
	// held is set once what was opened is in place, and mu is then kept
	// until the Vault is open.
	held := false
	defer func() {
		if held {
			s.mu.Unlock()
		}
	}()
	err := s.vault.Unlock(ctx, func(vault *page.Vault) error {
		opened := &Store{
			root: s.root, now: s.now, vault: vault, unlink: s.unlink,
			pages: map[string]page.Page{}, said: map[string]*conversations{},
		}
		if err := opened.loadCowork(ctx); err != nil {
			return err
		}
		s.mu.Lock()
		held = true
		s.pages, s.said, s.damaged, s.kids = opened.pages, opened.said, opened.damaged, nil
		return nil
	})
	if err != nil || !held {
		return err
	}
	return s.left.apply(s.Unsent())
}

func ptr[T any](v T) *T { return &v }

// Location is the folder the Cowork is kept in.
func (s *Store) Location() string { return s.root }

// Locked is nil where the Cowork is open, and otherwise why it takes no
// writing: page.ErrLocked or page.ErrKeyLost.
func (s *Store) Locked() error { return s.vault.Locked() }

// Damaged is nil, or one error naming each file of the Cowork that did
// not open and was left out of this session.
func (s *Store) Damaged() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.damaged
}

// reservedID is the ID of the reserved page of that mark, "" where
// there is none.
func (s *Store) reservedID(reserved string) string {
	for id, p := range s.pages {
		if p.Reserved == reserved {
			return id
		}
	}
	return ""
}

// put keeps p in its file and in memory, as the personal tasks leave a
// write of it that is no move.
func (s *Store) put(p page.Page) error {
	if err := s.written(&p); err != nil {
		return err
	}
	return s.seal(p)
}

// seal keeps p in its file and in memory as it stands.
func (s *Store) seal(p page.Page) error {
	if err := s.listTask(s.pages[p.ID], p); err != nil {
		return err
	}
	if err := s.vault.Put(p); err != nil {
		return err
	}
	s.pages[p.ID] = p
	s.kids = nil
	s.follow(p)
	return nil
}

// parentOf is the page a page is listed in: the trash for a trashed
// page, else its parent, and the top for a parent that is gone.
func (s *Store) parentOf(p page.Page) string {
	if p.TrashedAt != nil {
		return s.reservedID("trash")
	}
	if _, ok := s.pages[p.Parent]; !ok {
		return ""
	}
	return p.Parent
}

// children lists the IDs in the page id, "" for the top, by title, and
// keeps the index.
func (s *Store) childIDs(id string) []string {
	if s.kids == nil {
		s.kids = map[string][]string{}
		for pid, p := range s.pages {
			parent := s.parentOf(p)
			s.kids[parent] = append(s.kids[parent], pid)
		}
		for _, ids := range s.kids {
			slices.SortFunc(ids, func(a, b string) int { return strings.Compare(s.pages[a].Title, s.pages[b].Title) })
		}
	}
	return s.kids[id]
}

// nodeNamed says whether the page is one a node may be: its title is a
// name a node may have, or it is reserved. Others the node API does not
// show.
func nodeNamed(p page.Page) bool {
	if p.Reserved != "" {
		return true
	}
	name, err := document.NodeName(p.Title)
	return err == nil && name == p.Title
}

// pathOf is the titles from the top to the page id.
func (s *Store) pathOf(id string) string {
	var names []string
	for range 64 {
		p, ok := s.pages[id]
		if !ok {
			break
		}
		names = append(names, p.Title)
		id = s.parentOf(p)
	}
	slices.Reverse(names)
	return strings.Join(names, "/")
}

// idAt is the page at path p, "" and true for the top.
func (s *Store) idAt(p string) (string, bool) {
	id := ""
	if p == "" {
		return "", true
	}
	for _, name := range strings.Split(p, "/") {
		next := ""
		for _, kid := range s.childIDs(id) {
			if q := s.pages[kid]; q.Title == name && nodeNamed(q) && !unlisted(q) {
				next = kid
				break
			}
		}
		if next == "" {
			return "", false
		}
		id = next
	}
	return id, true
}

// sheetOf is the sheet of the page id, nil for the top or a page with
// none.
func (s *Store) sheetOf(id string) *cowork.Sheet { return s.pages[id].Sheet }

// nodeOf is the node the page projects as.
func (s *Store) nodeOf(p page.Page) document.Node {
	path := s.pathOf(p.ID)
	parent, _ := split(path)
	n := document.Node{
		ID: p.ID, Path: path, Parent: parent, Name: p.Title, Type: typeOf(p), Reserved: document.Reserved(p.Reserved),
		Body: p.Body, Properties: valuesOf(p.Properties, s.sheetOf(p.Parent)), Author: p.Author, Editor: p.Editor,
		Version: p.Version, CreatedAt: p.CreatedAt, ChangedAt: p.ChangedAt,
	}
	if n.Type == document.NodeDrawer {
		n.Drawer = drawerOf(p)
	}
	n.Schedule, n.Todo = itemsOf(p)
	if n.Type != document.NodeSchedule {
		n.Schedule = nil
	}
	if n.Type != document.NodeTodo {
		n.Todo = nil
	}
	if p.TrashedAt != nil {
		from := s.pathOf(p.Parent)
		n.TrashedFrom = &from
	}
	if p.File != nil {
		n.File = &document.FileInfo{MediaType: p.File.MediaType, Bytes: p.File.Bytes}
	}
	return n
}

// split is a path's parent and name.
func split(p string) (string, string) {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}

// pageOf is the page a node is: n's parent, or where it was before the
// trash, and its sheet and values keyed by IDs.
func (s *Store) pageOf(n document.Node) (page.Page, error) {
	old, existed := s.pages[n.ID]
	p := old
	p.ID = n.ID
	switch {
	case n.Reserved != "":
		p.Parent = ""
	case n.Parent == document.TrashPath:
		from := ""
		if n.TrashedFrom != nil {
			from = *n.TrashedFrom
		}
		id, ok := s.idAt(from)
		if !ok {
			id = ""
		}
		p.Parent = id
		if p.TrashedAt == nil {
			at := n.ChangedAt
			p.TrashedAt = &at
		}
	default:
		id, ok := s.idAt(n.Parent)
		if !ok {
			return page.Page{}, document.ErrUnknownPath
		}
		// Two pages may share a title, so a page that has not moved
		// keeps the parent it has rather than the first of that name.
		if existed && p.TrashedAt == nil && s.pathOf(p.Parent) == n.Parent {
			id = p.Parent
		}
		p.Parent, p.TrashedAt = id, nil
	}
	if !existed {
		p.Position = len(s.childIDs(p.Parent)) + 1
	}
	// A node says less than its page holds, so only what differs from
	// what the page projects as now is written.
	var was document.Node
	if existed {
		was = s.nodeOf(old)
	}
	moved := !existed || p.Parent != old.Parent
	// The trash takes a node's properties away and a restore brings back
	// what its drawer holds of them; the page keeps its values through both.
	trashing := !moved && (old.TrashedAt != nil || p.TrashedAt != nil)
	values, err := s.valuesAfter(p, was, n, moved, trashing)
	if err != nil {
		return page.Page{}, err
	}
	p.Kind, p.Reserved = kindOf(n.Type), string(n.Reserved)
	p.Title, p.Body, p.Properties = n.Name, n.Body, values
	p.Extra = maps.Clone(p.Extra)
	switch {
	case n.Type == document.NodeDrawer && n.Drawer != nil:
		if was.Type != document.NodeDrawer || !same(n.Drawer, was.Drawer) {
			sheet := newSheet(*n.Drawer, p.Sheet)
			p.Sheet, p.OwnSheet = &sheet, false
			p.Extra = drawerExtra(p.Extra, *n.Drawer)
		}
	case !existed || was.Type == document.NodeDrawer:
		p.Sheet = ownAlone(p.Sheet)
		p.OwnSheet = p.Sheet != nil
	}
	if !existed || !same(n.Todo, was.Todo) {
		p.Runs = nil
		if n.Todo != nil {
			for _, r := range n.Todo.Runs {
				p.Runs = append(p.Runs, page.Run{Bot: r.Bot, At: r.At, Outcome: string(r.Outcome), Note: r.Note})
			}
		}
	}
	if !existed || !same(n.File, was.File) {
		p.File = nil
		if n.File != nil {
			p.File = &page.FileInfo{MediaType: n.File.MediaType, Bytes: n.File.Bytes}
		}
	}
	p.Author, p.Editor, p.Version, p.CreatedAt, p.ChangedAt = n.Author, n.Editor, n.Version, n.CreatedAt, n.ChangedAt
	return p, nil
}

// write keeps n as it stands.
func (s *Store) write(n document.Node) error {
	p, err := s.pageOf(n)
	if err != nil {
		return err
	}
	return s.put(p)
}

// keepVersion keeps n as its version n.Version, made by kind.
func (s *Store) keepVersion(n document.Node, kind string) error {
	p, err := s.pageOf(n)
	if err != nil {
		return err
	}
	p.Tasks = nil
	return s.vault.PutVersion(page.Version{Page: p, Cause: kind, Path: n.Path, ParentSheet: s.sheetOf(p.Parent)})
}

// read answers the node at p, with its body. A path with no node is
// fs.ErrNotExist.
func (s *Store) read(p string) (document.Node, error) {
	id, ok := s.idAt(p)
	if !ok || id == "" {
		return document.Node{}, fs.ErrNotExist
	}
	return s.nodeOf(s.pages[id]), nil
}

// walk calls fn with each node under the drawer at p, empty for the top,
// and under each drawer below it.
func (s *Store) walk(p string, fn func(document.Node) error) error {
	children, err := s.children(p)
	if err != nil {
		return err
	}
	for _, n := range children {
		if err := fn(n); err != nil {
			return err
		}
		if n.Type == document.NodeDrawer {
			if err := s.walk(n.Path, fn); err != nil {
				return err
			}
		}
	}
	return nil
}

// children answers the nodes in the drawer at p with their bodies, by
// name.
func (s *Store) children(p string) ([]document.Node, error) {
	id, ok := s.idAt(p)
	if !ok {
		return []document.Node{}, nil
	}
	out := []document.Node{}
	for _, kid := range s.childIDs(id) {
		if q := s.pages[kid]; nodeNamed(q) && !unlisted(q) {
			out = append(out, s.nodeOf(q))
		}
	}
	return out, nil
}

// find answers the node id with its body. None is ErrUnknownNode.
func (s *Store) find(id string) (document.Node, error) {
	p, ok := s.pages[id]
	if !ok || !nodeNamed(p) {
		return document.Node{}, document.ErrUnknownNode
	}
	return s.nodeOf(p), nil
}

// drawerAt answers what the drawer at p says of its children: nil for
// the top. No node there is ErrUnknownPath, and one that is no drawer
// ErrNotDrawer.
func (s *Store) drawerAt(p string) (*document.Drawer, error) {
	if p == "" {
		return nil, nil
	}
	n, err := s.read(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, document.ErrUnknownPath
	}
	if err != nil {
		return nil, err
	}
	if n.Type != document.NodeDrawer || n.Drawer == nil {
		return nil, document.ErrNotDrawer
	}
	return n.Drawer, nil
}

// taken says whether the drawer at parent has a node of that name
// already. mine is the path of a node being moved, which is no
// obstacle.
func (s *Store) taken(parent, name, mine string) (bool, error) {
	id, ok := s.idAt(parent)
	if !ok {
		return false, nil
	}
	own, _ := s.idAt(mine)
	for _, kid := range s.childIDs(id) {
		if q := s.pages[kid]; q.Title == name && kid != own && !unlisted(q) {
			return true, nil
		}
	}
	return false, nil
}

// remove deletes cur and what it holds for good.
func (s *Store) remove(ctx context.Context, cur document.Node) error {
	ids := []string{cur.ID}
	for i := 0; i < len(ids); i++ {
		ids = append(ids, s.childIDs(ids[i])...)
	}
	return s.purge(ctx, ids)
}

// purge deletes the pages ids and every file of each, once what is kept
// of them elsewhere is gone (OnPurge).
func (s *Store) purge(ctx context.Context, ids []string) error {
	if s.purging != nil {
		if err := s.purging(ctx, ids); err != nil {
			return err
		}
	}
	// Kept before the files go, so that a page is never gone with nothing
	// that says it was deleted here.
	// Only a bot's memory is ever adopted again, so only its pages need it.
	memory := s.reservedID("memory")
	for _, id := range ids {
		if p, held := s.pages[id]; !held || !s.within(p, memory) {
			continue
		}
		if err := s.keepForgotten(id); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if err := s.vault.Remove(id); err != nil {
			return err
		}
	}
	for _, id := range ids {
		delete(s.pages, id)
		delete(s.said, id)
		delete(s.writes, id)
	}
	s.kids = nil
	return nil
}
