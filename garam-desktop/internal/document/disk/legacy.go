package disk

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// An earlier release (ADR-0290) kept the Cowork as a tree of markdown
// files: the node at path p was p.md, its children were in the folder p,
// a file node's file and a chat room's log were the file p, and each
// version was .history/<id>/<n>.md. Nothing in it was sealed. This file
// reads that tree, whatever shape each node has, and keeps every value of
// it as a sealed page (ADR-0371 decision 3): a value no field of a page
// holds is kept verbatim in the page's Extra rather than dropped.

const (
	legacyExt     = ".md"
	legacyHistory = ".history"
	legacyFence   = "---"
	// legacyShares is the shares file an earlier release kept beside the
	// Cowork's folder.
	legacyShares = "cowork-shares.json"
)

// legacyHead is what a legacy node file says above its body. Kind, Path
// and At are a version's alone.
type legacyHead struct {
	ID          string              `json:"id"`
	Type        document.NodeType   `json:"type"`
	Author      string              `json:"author,omitempty"`
	Editor      string              `json:"editor"`
	Version     int                 `json:"version"`
	Kind        string              `json:"kind,omitempty"`
	Path        *string             `json:"path,omitempty"`
	Created     *time.Time          `json:"created,omitempty"`
	Changed     *time.Time          `json:"changed,omitempty"`
	At          *time.Time          `json:"at,omitempty"`
	Properties  document.Properties `json:"properties"`
	Drawer      *document.Drawer    `json:"drawer,omitempty"`
	Schedule    *document.Schedule  `json:"schedule,omitempty"`
	Todo        *document.Todo      `json:"todo,omitempty"`
	TrashedFrom *string             `json:"trashedFrom,omitempty"`
	File        *document.FileInfo  `json:"file,omitempty"`
}

// knownKeys are the keys of a legacy head that a page has a field for.
var knownKeys = []string{
	"id", "type", "author", "editor", "version", "kind", "path", "created", "changed", "at", "properties",
	"drawer", "schedule", "todo", "trashedFrom", "file",
}

// errNotNode is a markdown file that holds no node's head.
var errNotNode = errors.New("not a node file")

// decodeLegacy reads a legacy node file: its head, the keys of the head
// no field holds, and its body. errNotNode where it does not open with a
// head.
func decodeLegacy(data []byte) (legacyHead, map[string]json.RawMessage, string, error) {
	text := string(data)
	if !strings.HasPrefix(text, legacyFence+"\n") {
		return legacyHead{}, nil, "", errNotNode
	}
	rest := text[len(legacyFence)+1:]
	end := strings.Index(rest, "\n"+legacyFence+"\n")
	if end < 0 {
		return legacyHead{}, nil, "", errNotNode
	}
	var obj strings.Builder
	obj.WriteString("{")
	for i, line := range strings.Split(rest[:end], "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			return legacyHead{}, nil, "", errNotNode
		}
		if i > 0 {
			obj.WriteString(",")
		}
		k, _ := json.Marshal(key)
		obj.Write(k)
		obj.WriteString(":")
		obj.WriteString(value)
	}
	obj.WriteString("}")
	var h legacyHead
	if err := json.Unmarshal([]byte(obj.String()), &h); err != nil || h.ID == "" || h.Type.Valid() != nil {
		return legacyHead{}, nil, "", errNotNode
	}
	var all map[string]json.RawMessage
	_ = json.Unmarshal([]byte(obj.String()), &all)
	extra := map[string]json.RawMessage{}
	for k, v := range all {
		if !slices.Contains(knownKeys, k) {
			extra["head:"+k] = v
		}
	}
	return h, extra, rest[end+len(legacyFence)+2:], nil
}

// legacyNode is one node file read from the old tree.
type legacyNode struct {
	path  string
	head  legacyHead
	extra map[string]json.RawMessage
	body  string
}

// readLegacy reads every node file under root outside .history, a folder
// before what it holds. It goes into every folder, a drawer's or not, so
// a node whose drawer's file is already gone is found where it was left.
func readLegacy(root, dir string) ([]legacyNode, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return nil, errorx.Wrap(err, "read a drawer of the earlier Cowork")
	}
	var out []legacyNode
	for _, e := range entries {
		if dir == "" && e.Name() == legacyHistory {
			continue
		}
		if e.IsDir() {
			// A drawer's own file is read first, so the folder below it
			// follows what it holds. A folder whose file is gone follows
			// the files beside it.
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(document.Join(dir, e.Name()))+legacyExt)); err == nil {
				continue
			}
			below, err := readLegacy(root, document.Join(dir, e.Name()))
			if err != nil {
				return nil, err
			}
			out = append(out, below...)
			continue
		}
		name, ok := strings.CutSuffix(e.Name(), legacyExt)
		if !ok || !e.Type().IsRegular() {
			continue
		}
		p := document.Join(dir, name)
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)+legacyExt))
		if err != nil {
			return nil, errorx.Wrap(err, "read a node of the earlier Cowork")
		}
		h, extra, body, err := decodeLegacy(data)
		if errors.Is(err, errNotNode) {
			continue
		}
		out = append(out, legacyNode{path: p, head: h, extra: extra, body: body})
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil || !st.IsDir() {
			continue
		}
		below, err := readLegacy(root, p)
		if err != nil {
			return nil, err
		}
		out = append(out, below...)
	}
	return out, nil
}

// hasLegacy says whether root holds a tree of an earlier release: a
// markdown file at any depth, a history folder or the shares file.
func hasLegacy(root string) bool {
	if _, err := os.Lstat(filepath.Join(root, legacyHistory)); err == nil {
		return true
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(root), legacyShares)); err == nil {
		return true
	}
	found := false
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.HasSuffix(e.Name(), legacyExt) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// reshape moves an earlier release's tree into sealed pages and removes
// the files it read, once: at the first start after the update, and again
// at the next if that start was cut short, which writes the same pages
// over themselves. What it removes it has sealed and read back.
func (s *Store) reshape(ctx context.Context) error {
	if !hasLegacy(s.root) {
		return nil
	}
	nodes, err := readLegacy(s.root, "")
	if err != nil {
		return err
	}
	pages, err := s.legacyPages(nodes)
	if err != nil {
		return err
	}
	// A page's file goes last, after its file, log and versions, so a page
	// that exists is whole and a start cut short skips it by its ID rather
	// than sealing it again over what the person may have changed since.
	for _, p := range pages {
		have, err := s.vault.Exists(p.ID)
		if err != nil {
			return err
		}
		if have {
			continue
		}
		if p.file != nil {
			if err := s.vault.PutFile(p.ID, p.file); err != nil {
				return err
			}
		}
		if p.log != nil {
			if err := s.vault.PutLog(p.ID, p.log); err != nil {
				return err
			}
		}
		for _, v := range p.versions {
			if err := s.vault.PutVersion(v); err != nil {
				return err
			}
		}
		if err := s.vault.Put(p.Page); err != nil {
			return err
		}
	}
	// Every page reads back before the plaintext goes. Each write has
	// reached the disk, its folder entry included, by then.
	for _, p := range pages {
		if _, err := s.vault.Get(p.ID); err != nil {
			return err
		}
	}
	if err := s.reshapeShares(); err != nil {
		return err
	}
	if err := s.removeLegacy(nodes); err != nil {
		return err
	}
	slog.InfoContext(ctx, "the personal Cowork was sealed", "pages", len(pages))
	return nil
}

// reshapeShares seals the shares file an earlier release kept.
func (s *Store) reshapeShares() error {
	path := filepath.Join(filepath.Dir(s.root), legacyShares)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errorx.Wrap(err, "read the shared pages of the earlier Cowork")
	}
	if _, err := s.vault.Blob(sharesBlob); errors.Is(err, fs.ErrNotExist) {
		if err := s.vault.PutBlob(sharesBlob, data); err != nil {
			return err
		}
		if _, err := s.vault.Blob(sharesBlob); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return errorx.Wrap(s.unlinkOnce(path), "remove the shared pages of the earlier Cowork")
}

// removeLegacy removes what reshape sealed, deepest first so a drawer's
// file goes after what is below it: each node's file, a file node's file
// or a room's log, the drawer's folder where it is empty then, and last
// the history. A file that is no node file stays where it is, and the
// folder that holds it. An error stops it: what is left is read again at
// the next start.
func (s *Store) removeLegacy(nodes []legacyNode) error {
	slices.SortStableFunc(nodes, func(a, b legacyNode) int { return strings.Count(b.path, "/") - strings.Count(a.path, "/") })
	for _, n := range nodes {
		at := filepath.Join(s.root, filepath.FromSlash(n.path))
		if n.head.Type == document.NodeFile || n.head.Type == document.NodeChatRoom {
			if err := s.unlinkOnce(at); err != nil {
				return errorx.Wrap(err, "remove a file of the earlier Cowork")
			}
		}
		if err := s.unlinkOnce(at + legacyExt); err != nil {
			return errorx.Wrap(err, "remove a node of the earlier Cowork")
		}
		if n.head.Type == document.NodeDrawer {
			// Only an empty folder goes: what else is in it is not ours.
			if err := s.unlinkOnce(at); err != nil && !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) {
				return errorx.Wrap(err, "remove a drawer of the earlier Cowork")
			}
		}
	}
	return errorx.Wrap(s.removeTree(filepath.Join(s.root, legacyHistory)), "remove the history of the earlier Cowork")
}

// unlinkOnce removes one file, and is not an error where it is gone.
func (s *Store) unlinkOnce(path string) error {
	if err := s.unlink(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// removeTree removes the history folder, version by version, so each
// removal goes through unlink.
func (s *Store) removeTree(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		at := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if err := s.removeTree(at); err != nil {
				return err
			}
			continue
		}
		if err := s.unlinkOnce(at); err != nil {
			return err
		}
	}
	return s.unlinkOnce(dir)
}

// sealedPage is a page made from a legacy node with what is kept beside
// it.
type sealedPage struct {
	page.Page
	file     []byte
	log      []byte
	versions []page.Version
}

// legacyPages makes the pages of the nodes read.
func (s *Store) legacyPages(nodes []legacyNode) ([]*sealedPage, error) {
	seen := map[string]bool{}
	byPath := map[string]*sealedPage{}
	out := make([]*sealedPage, 0, len(nodes))
	// Every drawer has its sheet before any node's values are read, since
	// a node in the trash is read before the drawer it left.
	for _, n := range nodes {
		id := n.head.ID
		if seen[id] {
			id = uuid.NewSHA1(uuid.NameSpaceOID, []byte(n.path)).String()
		}
		seen[id] = true
		sp := &sealedPage{Page: page.Page{
			ID: id, Kind: kindOf(n.head.Type), Title: leaf(n.path), Body: n.body,
			Properties: map[cowork.PropertyID]json.RawMessage{}, Extra: n.extra,
			Author: n.head.Author, Editor: n.head.Editor, Version: n.head.Version,
		}}
		if r := document.ReservedPaths[n.path]; r != "" {
			sp.Reserved = string(r)
		}
		if n.head.Created != nil {
			sp.CreatedAt = *n.head.Created
		}
		if n.head.Changed != nil {
			sp.ChangedAt = *n.head.Changed
		}
		if n.head.Type == document.NodeDrawer && n.head.Drawer != nil {
			d := *n.head.Drawer
			sh := newSheet(d, nil)
			sp.Sheet = &sh
			sp.Extra = drawerExtra(sp.Extra, d)
		}
		byPath[n.path] = sp
		out = append(out, sp)
	}
	for _, n := range nodes {
		sp := byPath[n.path]
		parentPath, _ := split(n.path)
		var parent *sealedPage
		if document.InTrash(n.path) && parentPath != document.TrashPath {
			parent = byPath[parentPath]
		} else if parentPath == document.TrashPath {
			// A node in the trash is listed there by its mark and keeps
			// the drawer it left as its parent, the top where that is
			// gone.
			if n.head.TrashedFrom != nil {
				parent = byPath[*n.head.TrashedFrom]
			}
			at := sp.ChangedAt
			sp.TrashedAt = &at
		} else {
			parent = byPath[parentPath]
		}
		if parent != nil {
			sp.Parent = parent.ID
		}
		var sheet *cowork.Sheet
		if parent != nil {
			sheet = parent.Sheet
		}
		s.legacyValues(&sp.Page, n.head, sheet)
		if err := s.legacyAttachments(sp, n); err != nil {
			return nil, err
		}
	}
	// A position among its siblings, by name.
	siblings := map[string][]*sealedPage{}
	for _, sp := range out {
		siblings[sp.Parent] = append(siblings[sp.Parent], sp)
	}
	for _, kids := range siblings {
		slices.SortFunc(kids, func(a, b *sealedPage) int { return strings.Compare(a.Title, b.Title) })
		for i, k := range kids {
			k.Position = i + 1
		}
	}
	history, err := s.legacyHistory(nodes, byPath)
	if err != nil {
		return nil, err
	}
	for _, sp := range out {
		sp.versions = history[sp.ID]
	}
	return out, nil
}

func leaf(p string) string { _, name := split(p); return name }

// legacyValues sets the values of p from a legacy head: the properties
// by the field of the parent's sheet, and a schedule's or a to-do's
// fields as built-in values. A value that cannot be placed stays in
// Extra as it was.
func (s *Store) legacyValues(p *page.Page, h legacyHead, parent *cowork.Sheet) {
	if p.Extra == nil {
		p.Extra = map[string]json.RawMessage{}
	}
	for name, v := range h.Properties {
		one, err := valuesFor(document.Properties{name: v}, parent)
		if err != nil {
			p.Extra["value:"+name] = raw(v)
			continue
		}
		for id, r := range one {
			p.Properties[id] = r
		}
	}
	items := map[cowork.PropertyID]json.RawMessage{}
	itemValues(items, h.Schedule, h.Todo)
	if _, err := cowork.Definitions(nil).Patch(nil, items); err != nil {
		if h.Schedule != nil {
			p.Extra["head:schedule"] = raw(h.Schedule)
		}
		if h.Todo != nil {
			p.Extra["head:todo"] = raw(h.Todo)
		}
	} else {
		for id, r := range items {
			p.Properties[id] = r
		}
		if h.Todo != nil {
			for _, r := range h.Todo.Runs {
				p.Runs = append(p.Runs, page.Run{Bot: r.Bot, At: r.At, Outcome: string(r.Outcome), Note: r.Note})
			}
		}
	}
	if h.File != nil {
		p.File = &page.FileInfo{MediaType: h.File.MediaType, Bytes: h.File.Bytes}
	}
	if len(p.Extra) == 0 {
		p.Extra = nil
	}
}

// legacyAttachments reads a file node's file and a room's log.
func (s *Store) legacyAttachments(sp *sealedPage, n legacyNode) error {
	if n.head.Type != document.NodeFile && n.head.Type != document.NodeChatRoom {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(n.path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errorx.Wrap(err, "read a file of the earlier Cowork")
	}
	if n.head.Type == document.NodeFile {
		sp.file = data
	} else {
		sp.log = data
	}
	return nil
}

// legacyHistory reads each node's versions from .history/<id>.
func (s *Store) legacyHistory(nodes []legacyNode, byPath map[string]*sealedPage) (map[string][]page.Version, error) {
	out := map[string][]page.Version{}
	done := map[string]bool{}
	for _, n := range nodes {
		id := n.head.ID
		sp := byPath[n.path]
		if done[id] || sp.ID != id {
			continue
		}
		done[id] = true
		dir := filepath.Join(s.root, legacyHistory, id)
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errorx.Wrap(err, "read a node's history of the earlier Cowork")
		}
		var parent *cowork.Sheet
		for _, q := range byPath {
			if sp.Parent != "" && q.ID == sp.Parent {
				parent = q.Sheet
			}
		}
		for _, e := range entries {
			num, ok := strings.CutSuffix(e.Name(), legacyExt)
			if !ok {
				continue
			}
			v, err := strconv.Atoi(num)
			if err != nil {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return nil, errorx.Wrap(err, "read a version of the earlier Cowork")
			}
			h, extra, body, err := decodeLegacy(data)
			if errors.Is(err, errNotNode) {
				continue
			}
			ver := page.Version{
				Page: page.Page{
					ID: id, Parent: sp.Parent, Kind: kindOf(h.Type), Title: sp.Title, Body: body,
					Properties: map[cowork.PropertyID]json.RawMessage{}, Extra: extra, Editor: h.Editor, Version: v,
				},
				Cause: h.Kind, ParentSheet: parent,
			}
			if h.Path != nil {
				ver.Path = *h.Path
				ver.Title = leaf(*h.Path)
			}
			if h.At != nil {
				ver.ChangedAt = *h.At
			}
			if h.Type == document.NodeDrawer && h.Drawer != nil {
				sh := newSheet(*h.Drawer, nil)
				ver.Sheet = &sh
				ver.Extra = drawerExtra(ver.Extra, *h.Drawer)
			}
			s.legacyValues(&ver.Page, h, parent)
			out[id] = append(out[id], ver)
		}
	}
	return out, nil
}
