// Package disk keeps a personal space's Cowork as files on this PC
// (ADR-0290), in the node format of an organization's (platform
// ADR-0287). The node at path p is the markdown file p.md: its
// properties and what garam records of it at the top, between "---"
// lines, one "key: value" a line with the value in JSON, which YAML
// reads too; its body after them. A drawer's children are in the
// directory p beside it, and a file node's file is the file p. Each
// version is kept as such a file under .history/<node id>/, so the
// person's bots read the tree as it stands without garam.
package disk

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
	// ext is the extension of a node's own file.
	ext = ".md"
	// historyDir holds the versions, by node ID.
	historyDir = ".history"
	// fence opens and closes the head of a node's file.
	fence = "---"
	// garamAuthor writes the reserved drawers.
	garamAuthor = "garam"
)

// Store keeps one personal Cowork under its root. One store writes it:
// its methods are serialized, and a node is found by its ID through an
// index of paths that is read again from the disk when it misses.
type Store struct {
	root string
	now  func() time.Time

	mu    sync.Mutex
	index map[string]string
}

var _ document.NodeStore = (*Store)(nil)

// Root is the folder a personal Cowork is kept in: cowork beside the
// hub's database, whose path is hubPath.
func Root(hubPath string) string {
	return filepath.Join(filepath.Dir(hubPath), "cowork")
}

// Open opens the Cowork kept under root, creating root (0700) and the
// reserved drawers where they are missing.
func Open(root string, now func() time.Time) (*Store, error) {
	if err := os.MkdirAll(root, dirMode); err != nil {
		return nil, errorx.Wrap(err, "create the Cowork folder")
	}
	if err := os.Chmod(root, dirMode); err != nil {
		return nil, errorx.Wrap(err, "make the Cowork folder private")
	}
	s := &Store{root: root, now: now}
	for p := range document.ReservedPaths {
		if _, err := os.Lstat(s.file(p)); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, errorx.Wrap(err, "read a reserved drawer")
		}
		at := now().UTC()
		dr := document.DefaultDrawer()
		n := document.Node{
			ID: uuid.NewString(), Path: p, Name: p, Type: document.NodeDrawer, Properties: document.Properties{},
			Drawer: &dr, Author: garamAuthor, Editor: garamAuthor, Version: 1, CreatedAt: at, ChangedAt: at,
		}
		if err := s.write(n); err != nil {
			return nil, err
		}
	}
	if err := s.reindex(); err != nil {
		return nil, err
	}
	return s, nil
}

// Location is the folder the Cowork is kept in.
func (s *Store) Location() string { return s.root }

// file is the node file of the node at p, and place the directory of a
// drawer or the file of a file node there.
func (s *Store) file(p string) string  { return s.place(p) + ext }
func (s *Store) place(p string) string { return filepath.Join(s.root, filepath.FromSlash(p)) }

// head is what a node's file says above its body. Kind, Path and At
// are a version's alone.
type head struct {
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

// encode writes h and body as a node file: each key of h that is set on
// a line of its own, in h's order.
func encode(h head, body string) ([]byte, error) {
	raw, err := json.Marshal(h)
	if err != nil {
		return nil, errorx.Wrap(err, "encode a node")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out bytes.Buffer
	out.WriteString(fence + "\n")
	if _, err := dec.Token(); err != nil {
		return nil, errorx.Wrap(err, "encode a node")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, errorx.Wrap(err, "encode a node")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, errorx.Wrap(err, "encode a node")
		}
		out.WriteString(key.(string) + ": ")
		out.Write(value)
		out.WriteString("\n")
	}
	out.WriteString(fence + "\n")
	out.WriteString(body)
	return out.Bytes(), nil
}

// errNotNode is a markdown file that holds no node's head.
var errNotNode = errors.New("not a node file")

// decode reads a node file: errNotNode where it does not open with a
// head.
func decode(data []byte) (head, string, error) {
	text := string(data)
	if !strings.HasPrefix(text, fence+"\n") {
		return head{}, "", errNotNode
	}
	rest := text[len(fence)+1:]
	end := strings.Index(rest, "\n"+fence+"\n")
	if end < 0 {
		return head{}, "", errNotNode
	}
	var obj strings.Builder
	obj.WriteString("{")
	for i, line := range strings.Split(rest[:end], "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			return head{}, "", errorx.New(errorx.KindInternal, "a node file's head has a line that is not \"key: value\"")
		}
		if i > 0 {
			obj.WriteString(",")
		}
		k, err := json.Marshal(key)
		if err != nil {
			return head{}, "", errorx.Wrap(err, "read a node file's head")
		}
		obj.Write(k)
		obj.WriteString(":")
		obj.WriteString(value)
	}
	obj.WriteString("}")
	var h head
	if err := json.Unmarshal([]byte(obj.String()), &h); err != nil {
		return head{}, "", errorx.Wrap(err, "read a node file's head")
	}
	if h.ID == "" || h.Type.Valid() != nil {
		return head{}, "", errorx.New(errorx.KindInternal, "a node file's head names no ID or no type")
	}
	return h, rest[end+len(fence)+2:], nil
}

// read answers the node at p, with its body. A path with no node file
// is fs.ErrNotExist.
func (s *Store) read(p string) (document.Node, error) {
	data, err := os.ReadFile(s.file(p))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return document.Node{}, err
		}
		return document.Node{}, errorx.Wrap(err, "read a node")
	}
	h, body, err := decode(data)
	if err != nil {
		return document.Node{}, err
	}
	parent, name := split(p)
	n := document.Node{
		ID: h.ID, Path: p, Parent: parent, Name: name, Type: h.Type, Reserved: document.ReservedPaths[p], Body: body,
		Properties: h.Properties, Drawer: h.Drawer, Schedule: h.Schedule, Todo: h.Todo, TrashedFrom: h.TrashedFrom,
		File: h.File, Author: h.Author, Editor: h.Editor, Version: h.Version,
	}
	if n.Properties == nil {
		n.Properties = document.Properties{}
	}
	if h.Created != nil {
		n.CreatedAt = *h.Created
	}
	if h.Changed != nil {
		n.ChangedAt = *h.Changed
	}
	return n, nil
}

// write keeps n as it stands in its node file, and makes a drawer's
// directory.
func (s *Store) write(n document.Node) error {
	created, changed := n.CreatedAt, n.ChangedAt
	data, err := encode(head{
		ID: n.ID, Type: n.Type, Author: n.Author, Editor: n.Editor, Version: n.Version, Created: &created,
		Changed: &changed, Properties: n.Properties, Drawer: n.Drawer, Schedule: n.Schedule, Todo: n.Todo,
		TrashedFrom: n.TrashedFrom, File: n.File,
	}, n.Body)
	if err != nil {
		return err
	}
	if n.Type == document.NodeDrawer {
		if err := os.MkdirAll(s.place(n.Path), dirMode); err != nil {
			return errorx.Wrap(err, "create a drawer's folder")
		}
	}
	return atomic(s.file(n.Path), data)
}

// keepVersion keeps n as its version n.Version, made by kind.
func (s *Store) keepVersion(n document.Node, kind string) error {
	p, at := n.Path, n.ChangedAt
	data, err := encode(head{
		ID: n.ID, Type: n.Type, Editor: n.Editor, Version: n.Version, Kind: kind, Path: &p, At: &at,
		Properties: n.Properties, Drawer: n.Drawer, Schedule: n.Schedule, Todo: n.Todo,
	}, n.Body)
	if err != nil {
		return err
	}
	dir := filepath.Join(s.root, historyDir, n.ID)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return errorx.Wrap(err, "create a node's history")
	}
	return atomic(filepath.Join(dir, versionFile(n.Version)), data)
}

// atomic writes data to path through a file beside it, so a reader
// finds the old file or the new one and never a part.
func atomic(path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(errorx.Wrap(err, "write a Cowork file"), tmp.Close())
	}
	if err := tmp.Chmod(fileMode); err != nil {
		return errors.Join(errorx.Wrap(err, "write a Cowork file"), tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	return nil
}

// split is a path's parent and name.
func split(p string) (string, string) {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}

// walk calls fn with each node under the drawer at p, empty for the top,
// and under each drawer below it, without their bodies' being cut. A
// markdown file that is not a node file is no node.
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

// children answers the nodes in the drawer at p with their bodies: the
// node files in its folder whose names a node may have, and the
// reserved drawers at the top.
func (s *Store) children(p string) ([]document.Node, error) {
	entries, err := os.ReadDir(s.place(p))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return []document.Node{}, nil
		}
		return nil, errorx.Wrap(err, "read a drawer")
	}
	out := []document.Node{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ext)
		if !ok || !e.Type().IsRegular() {
			continue
		}
		if !(p == "" && document.ReservedPaths[name] != "") {
			if n, err := document.NodeName(name); err != nil || n != name {
				continue
			}
		}
		n, err := s.read(document.Join(p, name))
		if errors.Is(err, errNotNode) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// reindex reads every node's path by its ID.
func (s *Store) reindex() error {
	index := map[string]string{}
	err := s.walk("", func(n document.Node) error {
		if _, ok := index[n.ID]; !ok {
			index[n.ID] = n.Path
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.index = index
	return nil
}

// find answers the node id with its body, reading the paths again when
// the index is out of date. None is ErrUnknownNode.
func (s *Store) find(id string) (document.Node, error) {
	if p, ok := s.index[id]; ok {
		if n, err := s.read(p); err == nil && n.ID == id {
			return n, nil
		}
	}
	if err := s.reindex(); err != nil {
		return document.Node{}, err
	}
	p, ok := s.index[id]
	if !ok {
		return document.Node{}, document.ErrUnknownNode
	}
	n, err := s.read(p)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotNode) {
		return document.Node{}, document.ErrUnknownNode
	}
	return n, err
}

// drawerAt answers what the drawer at p says of its children: nil for
// the top. No node there is ErrUnknownPath, and one that is no drawer
// ErrNotDrawer.
func (s *Store) drawerAt(p string) (*document.Drawer, error) {
	if p == "" {
		return nil, nil
	}
	n, err := s.read(p)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotNode) {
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

// taken says whether the drawer at parent has no room for a node named
// name: its node file or its folder or file is there already. mine is
// the path of a node being moved, whose own files are no obstacle.
func (s *Store) taken(parent, name, mine string) (bool, error) {
	p := document.Join(parent, name)
	for _, path := range []string{s.file(p), s.place(p)} {
		if mine != "" && (path == s.file(mine) || path == s.place(mine)) {
			continue
		}
		if _, err := os.Lstat(path); err == nil {
			return true, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, errorx.Wrap(err, "read a drawer")
		}
	}
	return false, nil
}
