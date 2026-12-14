package disk

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// versionFile is the name of version v's file in a node's history.
func versionFile(v int) string { return strconv.Itoa(v) + ext }

// writable refuses a node the person does not change here: a reserved
// drawer, what is in the trash and what is in the bots' memory.
func writable(n document.Node) error {
	if n.Reserved != "" || document.InTrash(n.Path) || document.InMemory(n.Path) {
		return document.ErrReserved
	}
	return nil
}

// Children implements document.NodeStore.
func (s *Store) Children(_ context.Context, parent string) ([]document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	parent, err := document.CleanPath(parent)
	if err != nil {
		return nil, err
	}
	if _, err := s.drawerAt(parent); err != nil {
		return nil, err
	}
	out, err := s.children(parent)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Body = ""
	}
	slices.SortFunc(out, func(a, b document.Node) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Node implements document.NodeStore.
func (s *Store) Node(_ context.Context, id string) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(id)
}

// CreateNode implements document.NodeStore.
func (s *Store) CreateNode(_ context.Context, author string, d document.NodeDraft) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.create(author, d)
}

// create makes a node; the caller holds the store.
func (s *Store) create(author string, d document.NodeDraft) (document.Node, error) {
	parent, err := document.CleanPath(d.Parent)
	if err != nil {
		return document.Node{}, err
	}
	if document.InTrash(parent) || document.InMemory(parent) {
		return document.Node{}, document.ErrReserved
	}
	in, err := s.drawerAt(parent)
	if err != nil {
		return document.Node{}, err
	}
	at := s.now().UTC()
	if d, err = d.Prepare(in, author, at); err != nil {
		return document.Node{}, err
	}
	if err := s.roomAt(d.Schedule); err != nil {
		return document.Node{}, err
	}
	p := document.Join(parent, d.Name)
	if d.Type == document.NodeDrawer {
		if err := document.CheckDrawerDepth(p, 0); err != nil {
			return document.Node{}, err
		}
	}
	if taken, err := s.taken(parent, d.Name, ""); err != nil {
		return document.Node{}, err
	} else if taken {
		return document.Node{}, document.ErrTaken
	}
	n := document.Node{
		ID: uuid.NewString(), Path: p, Parent: parent, Name: d.Name, Type: d.Type, Body: *d.Body,
		Properties: d.Properties, Drawer: d.Drawer, Schedule: d.Schedule, Todo: d.Todo, Author: author, Editor: author, Version: 1, CreatedAt: at, ChangedAt: at,
	}
	if err := s.write(n); err != nil {
		return document.Node{}, err
	}
	if err := s.keepVersion(n, document.VersionCreate); err != nil {
		return document.Node{}, err
	}
	s.index[n.ID] = p
	return n, nil
}

// ChangeNode implements document.NodeStore. A drawer whose fields
// change keeps, in each of its children, the values its fields still
// hold.
func (s *Store) ChangeNode(_ context.Context, editor, id string, c document.NodeChange) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	return s.change(editor, cur, c)
}

// change changes cur; the caller holds the store.
func (s *Store) change(editor string, cur document.Node, c document.NodeChange) (document.Node, error) {
	if err := writable(cur); err != nil {
		return document.Node{}, err
	}
	in, err := s.drawerAt(cur.Parent)
	if err != nil {
		return document.Node{}, err
	}
	old := func(v int) (string, error) {
		ver, err := s.version(cur.ID, v)
		return ver.Body, err
	}
	next, err := document.ApplyNode(cur, in, editor, c, old)
	if err != nil {
		return document.Node{}, err
	}
	if c.Schedule != nil {
		if err := s.roomAt(next.Schedule); err != nil {
			return document.Node{}, err
		}
	}
	next.ChangedAt = s.now().UTC()
	if err := s.write(next); err != nil {
		return document.Node{}, err
	}
	if err := s.keepVersion(next, document.VersionEdit); err != nil {
		return document.Node{}, err
	}
	if c.Drawer != nil && next.Type == document.NodeDrawer {
		if err := s.refit(next.Path, next.Drawer); err != nil {
			return document.Node{}, err
		}
	}
	return next, nil
}

// roomAt refuses a schedule whose room is not a chat room of the Cowork
// outside the trash and the bots' memory.
func (s *Store) roomAt(sc *document.Schedule) error {
	if sc == nil || sc.Room == "" {
		return nil
	}
	room, err := s.find(sc.Room)
	if errors.Is(err, document.ErrUnknownNode) {
		return document.ErrRoom
	}
	if err != nil {
		return err
	}
	if room.Type != document.NodeChatRoom || document.InTrash(room.Path) || document.InMemory(room.Path) {
		return document.ErrRoom
	}
	return nil
}

// refit keeps, in each child of the drawer at p, the values the
// drawer's fields hold.
func (s *Store) refit(p string, d *document.Drawer) error {
	children, err := s.children(p)
	if err != nil {
		return err
	}
	for _, n := range children {
		kept := d.Fit(n.Properties)
		if len(kept) == len(n.Properties) {
			continue
		}
		n.Properties = kept
		if err := s.write(n); err != nil {
			return err
		}
	}
	return nil
}

// drawerHeight is how many levels of drawers the drawer at p holds
// below it, 0 where it holds none.
func (s *Store) drawerHeight(p string) (int, error) {
	deepest := 0
	err := s.walk(p, func(n document.Node) error {
		if n.Type == document.NodeDrawer {
			deepest = max(deepest, document.Depth(n.Path))
		}
		return nil
	})
	if err != nil || deepest == 0 {
		return 0, err
	}
	return deepest - document.Depth(p), nil
}

// freeName is name, or name with the lowest " (n)" that the drawer at
// parent has room for.
func (s *Store) freeName(parent, name string) (string, error) {
	for i := 1; ; i++ {
		try := name
		if i > 1 {
			try = name + " (" + strconv.Itoa(i) + ")"
		}
		taken, err := s.taken(parent, try, "")
		if err != nil || !taken {
			return try, err
		}
	}
}

// relocate moves cur and what it holds to name in the drawer at parent,
// whose drawer is in, keeping the properties that drawer's fields hold,
// and records it as a version of kind. trashedFrom is set on cur, and
// cleared where nil.
func (s *Store) relocate(editor string, cur document.Node, parent, name string, in *document.Drawer, kind string, trashedFrom *string) (document.Node, error) {
	to := document.Join(parent, name)
	if cur.Type == document.NodeDrawer {
		height, err := s.drawerHeight(cur.Path)
		if err != nil {
			return document.Node{}, err
		}
		if err := document.CheckDrawerDepth(to, height); err != nil {
			return document.Node{}, err
		}
	}
	next := cur
	if !document.InTrash(to) {
		next.Properties = in.Fit(cur.Properties)
	}
	if to != cur.Path {
		if taken, err := s.taken(parent, name, cur.Path); err != nil {
			return document.Node{}, err
		} else if taken {
			return document.Node{}, document.ErrTaken
		}
		if err := os.Rename(s.file(cur.Path), s.file(to)); err != nil {
			return document.Node{}, errorx.Wrap(err, "move a node")
		}
		if err := os.Rename(s.place(cur.Path), s.place(to)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return document.Node{}, errorx.Wrap(err, "move a node")
		}
	}
	next.Path, next.Parent, next.Name = to, parent, name
	next.TrashedFrom = trashedFrom
	next.Editor = editor
	next.Version = cur.Version + 1
	next.ChangedAt = s.now().UTC()
	if err := s.write(next); err != nil {
		return document.Node{}, err
	}
	if err := s.keepVersion(next, kind); err != nil {
		return document.Node{}, err
	}
	return next, s.reindex()
}

// MoveNode implements document.NodeStore.
func (s *Store) MoveNode(_ context.Context, editor, id string, m document.NodeMove) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	if err := writable(cur); err != nil {
		return document.Node{}, err
	}
	parent, err := document.CleanPath(m.Parent)
	if err != nil {
		return document.Node{}, err
	}
	if document.InTrash(parent) || document.InMemory(parent) {
		return document.Node{}, document.ErrReserved
	}
	if document.Within(parent, cur.Path) {
		return document.Node{}, document.ErrIntoItself
	}
	name := cur.Name
	if m.Name != "" {
		if name, err = document.NodeName(m.Name); err != nil {
			return document.Node{}, err
		}
	}
	if parent == cur.Parent && name == cur.Name {
		return document.Node{}, document.ErrNoChange
	}
	in, err := s.drawerAt(parent)
	if err != nil {
		return document.Node{}, err
	}
	return s.relocate(editor, cur, parent, name, in, document.VersionMove, nil)
}

// TrashNode implements document.NodeStore.
func (s *Store) TrashNode(_ context.Context, editor, id string) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	if err := writable(cur); err != nil {
		return document.Node{}, err
	}
	name, err := s.freeName(document.TrashPath, cur.Name)
	if err != nil {
		return document.Node{}, err
	}
	from := cur.Parent
	return s.relocate(editor, cur, document.TrashPath, name, nil, document.VersionTrash, &from)
}

// RestoreNode implements document.NodeStore.
func (s *Store) RestoreNode(_ context.Context, editor, id string) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	if cur.Parent != document.TrashPath || cur.TrashedFrom == nil {
		return document.Node{}, document.ErrNotTrashed
	}
	parent := *cur.TrashedFrom
	in, err := s.drawerAt(parent)
	if err != nil {
		// The drawer it was in is gone or is no drawer now: it comes
		// back at the top.
		if !errorx.IsKind(err, errorx.KindNotFound) && !errors.Is(err, document.ErrNotDrawer) {
			return document.Node{}, err
		}
		parent, in = "", nil
	}
	if parent != "" && cur.Type == document.NodeDrawer {
		height, err := s.drawerHeight(cur.Path)
		if err != nil {
			return document.Node{}, err
		}
		if document.CheckDrawerDepth(document.Join(parent, cur.Name), height) != nil {
			parent, in = "", nil
		}
	}
	name, err := s.freeName(parent, cur.Name)
	if err != nil {
		return document.Node{}, err
	}
	return s.relocate(editor, cur, parent, name, in, document.VersionRestore, nil)
}

// PurgeNode implements document.NodeStore: the node's files, what it
// holds and the history of each go.
func (s *Store) PurgeNode(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.find(id)
	if err != nil {
		return err
	}
	if cur.Reserved != "" || !document.InTrash(cur.Path) {
		return document.ErrNotTrashed
	}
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

// version reads version v of the node id. None is ErrUnknownVersion.
func (s *Store) version(id string, v int) (document.NodeVersion, error) {
	data, err := os.ReadFile(filepath.Join(s.root, historyDir, id, versionFile(v)))
	if errors.Is(err, fs.ErrNotExist) {
		return document.NodeVersion{}, document.ErrUnknownVersion
	}
	if err != nil {
		return document.NodeVersion{}, errorx.Wrap(err, "read a version")
	}
	h, body, err := decode(data)
	if err != nil {
		return document.NodeVersion{}, err
	}
	out := document.NodeVersion{
		Version: h.Version, Kind: h.Kind, Body: body, Properties: h.Properties, Drawer: h.Drawer,
		Schedule: h.Schedule, Todo: h.Todo, Editor: h.Editor,
	}
	if h.Path != nil {
		out.Path = *h.Path
	}
	if h.At != nil {
		out.At = *h.At
	}
	if out.Properties == nil {
		out.Properties = document.Properties{}
	}
	return out, nil
}

// Versions implements document.NodeStore: the first first, without
// their bodies.
func (s *Store) Versions(_ context.Context, id string) ([]document.NodeVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.find(id); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(s.root, historyDir, id))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errorx.Wrap(err, "read a node's history")
	}
	out := []document.NodeVersion{}
	for _, e := range entries {
		v, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ext))
		if err != nil || !strings.HasSuffix(e.Name(), ext) {
			continue
		}
		ver, err := s.version(id, v)
		if err != nil {
			return nil, err
		}
		ver.Body = ""
		out = append(out, ver)
	}
	slices.SortFunc(out, func(a, b document.NodeVersion) int { return cmp.Compare(a.Version, b.Version) })
	return out, nil
}

// Version implements document.NodeStore.
func (s *Store) Version(_ context.Context, id string, v int) (document.NodeVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.find(id); err != nil {
		return document.NodeVersion{}, err
	}
	return s.version(id, v)
}

// Search implements document.NodeStore. A name or a body holds the
// query where it holds it in any case. The trash is searched only when
// under is in it, and so is the bots' memory.
func (s *Store) Search(_ context.Context, under, query string) ([]document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	under, err := document.CleanPath(under)
	if err != nil {
		return nil, err
	}
	if query, err = document.Query(query); err != nil {
		return nil, err
	}
	if _, err := s.drawerAt(under); err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	found := []document.Node{}
	err = s.walk(under, func(n document.Node) error {
		if n.Reserved != "" || document.InTrash(n.Path) && !document.InTrash(under) ||
			document.InMemory(n.Path) && !document.InMemory(under) {
			return nil
		}
		if strings.Contains(strings.ToLower(n.Name), q) || strings.Contains(strings.ToLower(n.Body), q) {
			n.Body = ""
			found = append(found, n)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(found, func(a, b document.Node) int { return b.ChangedAt.Compare(a.ChangedAt) })
	return found[:min(len(found), document.SearchResults)], nil
}

// Backlinks implements document.NodeStore by a walk of the tree.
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

// PutFile implements document.NodeStore. The file's media type is read
// from the node's name.
func (s *Store) PutFile(_ context.Context, editor, id string, data []byte) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	if err := writable(cur); err != nil {
		return document.Node{}, err
	}
	if cur.Type != document.NodeFile {
		return document.Node{}, document.ErrNotFile
	}
	if len(data) > document.MaxFileBytes {
		return document.Node{}, document.ErrFileSize
	}
	if err := atomic(s.place(cur.Path), data); err != nil {
		return document.Node{}, err
	}
	media := mime.TypeByExtension(filepath.Ext(cur.Name))
	if media == "" {
		media = "application/octet-stream"
	}
	next := cur
	next.File = &document.FileInfo{MediaType: media, Bytes: len(data)}
	next.Editor = editor
	next.Version = cur.Version + 1
	next.ChangedAt = s.now().UTC()
	if err := s.write(next); err != nil {
		return document.Node{}, err
	}
	if err := s.keepVersion(next, document.VersionFile); err != nil {
		return document.Node{}, err
	}
	return next, nil
}

// File implements document.NodeStore.
func (s *Store) File(_ context.Context, id string) (document.Node, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.find(id)
	if err != nil {
		return document.Node{}, nil, err
	}
	if n.Type != document.NodeFile {
		return document.Node{}, nil, document.ErrNotFile
	}
	if n.File == nil {
		return document.Node{}, nil, document.ErrNoFile
	}
	data, err := os.ReadFile(s.place(n.Path))
	if errors.Is(err, fs.ErrNotExist) {
		return document.Node{}, nil, document.ErrNoFile
	}
	if err != nil {
		return document.Node{}, nil, errorx.Wrap(err, "read a file node's file")
	}
	return n, data, nil
}

// Tree implements document.NodeStore: what is outside the trash and
// the bots' memory, without bodies, a drawer before what it holds.
func (s *Store) Tree(_ context.Context) ([]document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []document.Node{}
	err := s.walk("", func(n document.Node) error {
		if n.Reserved != "" || document.InTrash(n.Path) || document.InMemory(n.Path) {
			return nil
		}
		n.Body = ""
		out = append(out, n)
		return nil
	})
	return out, err
}

// items answers every node of type t outside the trash and the bots'
// memory that keep holds, without their bodies.
func (s *Store) items(t document.NodeType, keep func(document.Node) bool) ([]document.Node, error) {
	out := []document.Node{}
	err := s.walk("", func(n document.Node) error {
		if n.Type != t || document.InTrash(n.Path) || document.InMemory(n.Path) || !keep(n) {
			return nil
		}
		n.Body = ""
		out = append(out, n)
		return nil
	})
	return out, err
}

// MySchedule implements document.NodeStore.
func (s *Store) MySchedule(_ context.Context) ([]document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	out, err := s.items(document.NodeSchedule, func(n document.Node) bool {
		if n.Schedule == nil {
			return false
		}
		end := n.Schedule.Start
		if n.Schedule.End != nil {
			end = *n.Schedule.End
		}
		return !end.Before(now)
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b document.Node) int {
		return cmp.Or(a.Schedule.Start.Compare(b.Schedule.Start), strings.Compare(a.ID, b.ID))
	})
	return out[:min(len(out), document.MyItems)], nil
}

// MyTodos implements document.NodeStore.
func (s *Store) MyTodos(_ context.Context) ([]document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, err := s.items(document.NodeTodo, func(n document.Node) bool {
		return n.Todo != nil && n.Todo.Status != document.TodoDone
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b document.Node) int {
		x, y := a.Todo.Due, b.Todo.Due
		switch {
		case x == y:
			return cmp.Or(b.ChangedAt.Compare(a.ChangedAt), strings.Compare(a.ID, b.ID))
		case x == "":
			return 1
		case y == "":
			return -1
		}
		return strings.Compare(x, y)
	})
	return out[:min(len(out), document.MyItems)], nil
}

// RecordRun implements document.NodeStore.
func (s *Store) RecordRun(_ context.Context, bot, id string, r document.TodoRun) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.find(id)
	if err != nil {
		return document.Node{}, err
	}
	at := s.now().UTC()
	r.At = at
	next, err := document.ApplyRun(cur, bot, r)
	if err != nil {
		return document.Node{}, err
	}
	next.ChangedAt = at
	if err := s.write(next); err != nil {
		return document.Node{}, err
	}
	if err := s.keepVersion(next, document.VersionRun); err != nil {
		return document.Node{}, err
	}
	return next, nil
}
