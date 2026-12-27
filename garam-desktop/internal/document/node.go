package document

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// A personal space's Cowork is a tree of nodes kept on this PC
// (ADR-0290), in the format of an organization's (platform ADR-0287),
// whose rules this file copies: platform/internal is the platform
// module's own, in garam-server, and the desktop module cannot import
// it. Every node is a
// markdown body plus properties, and its path, the names from the top
// joined by "/", is its key. Only a drawer holds children; a drawer is a
// folder and a database at once, whose fields its children's properties
// follow.

// NodeType is what a node is. The seven are fixed for the first release.
type NodeType string

// The types of node.
const (
	NodeDrawer   NodeType = "drawer"
	NodePage     NodeType = "page"
	NodeChatRoom NodeType = "chat_room"
	NodeSchedule NodeType = "schedule"
	NodeTodo     NodeType = "todo"
	NodeFile     NodeType = "file"
	NodeCanvas   NodeType = "canvas"
)

// NodeTypes are the types a node may be.
var NodeTypes = []NodeType{NodeDrawer, NodePage, NodeChatRoom, NodeSchedule, NodeTodo, NodeFile, NodeCanvas}

// Reserved names a drawer garam keeps at the top of every Cowork; the
// person neither makes, moves, renames nor trashes one.
type Reserved string

// The reserved drawers.
const (
	// ReservedTrash holds what was deleted until it is deleted for good
	// or restored.
	ReservedTrash Reserved = "trash"
	// ReservedMemory holds the bots' memory: a bot's memory is the bot's
	// and its owner's (#2889). The owner of this PC reads it and writes
	// nothing in it here.
	ReservedMemory Reserved = "memory"
)

// The paths of the reserved drawers. A name the person gives never
// starts with a dot, so neither can be taken.
const (
	TrashPath  = ".trash"
	MemoryPath = ".memory"
)

// ReservedPaths are the reserved drawers by path.
var ReservedPaths = map[string]Reserved{TrashPath: ReservedTrash, MemoryPath: ReservedMemory}

// FieldKind is what a drawer field holds.
type FieldKind string

// The kinds of field.
const (
	FieldText     FieldKind = "text"
	FieldNumber   FieldKind = "number"
	FieldDate     FieldKind = "date"
	FieldPerson   FieldKind = "person"
	FieldSelect   FieldKind = "select"
	FieldCheckbox FieldKind = "checkbox"
)

// FieldKinds are the kinds a field may be.
var FieldKinds = []FieldKind{FieldText, FieldNumber, FieldDate, FieldPerson, FieldSelect, FieldCheckbox}

// View is how a drawer shows its children.
type View string

// The views of a drawer.
const (
	ViewList     View = "list"
	ViewTable    View = "table"
	ViewBoard    View = "board"
	ViewCalendar View = "calendar"
)

// Views are the views a drawer may have.
var Views = []View{ViewList, ViewTable, ViewBoard, ViewCalendar}

// The limits of the tree, beside MaxContentBytes for a body. A personal
// Cowork has no limit on what it holds in all: the disk is the person's.
const (
	// MaxDrawerDepth is how deep drawers nest: a drawer at the top is
	// at depth 1, and none is deeper than 3. The reserved trash is not
	// counted, so a deleted drawer keeps what it held.
	MaxDrawerDepth = 3
	MaxNameRunes   = 100
	MaxFields      = 30
	MaxFieldRunes  = 50
	MaxOptions     = 50
	MaxOptionRunes = 50
	MaxTextRunes   = 1000
	MaxPersonRunes = 200
	MaxFileBytes   = 8 << 20
	MaxSearchRunes = 200
	SearchResults  = 50
)

// Sentinel errors.
var (
	ErrNodeName = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.name",
		fmt.Sprintf("a name is 1 to %d characters on one line, with no \"/\", and does not start with \".\"", MaxNameRunes),
		map[string]string{"max": strconv.Itoa(MaxNameRunes)})
	ErrNodeType  = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.type", "a node is a drawer (a folder), page, chat_room, schedule, todo, file or canvas", nil)
	ErrNodeBody  = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.body", "this type of node keeps no body", nil)
	ErrPath      = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.path", "a path is names joined by \"/\"", nil)
	ErrNotDrawer = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.not_drawer", "only a folder holds other nodes", nil)
	ErrDepth     = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.depth",
		fmt.Sprintf("folders nest at most %d deep", MaxDrawerDepth), map[string]string{"max": strconv.Itoa(MaxDrawerDepth)})
	ErrIntoItself = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.into_itself", "a folder does not move into itself or what it holds", nil)
	ErrField      = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.field",
		fmt.Sprintf("a folder has at most %d fields, each with a name of 1 to %d characters unique in the folder and a kind of text, number, date, person, select or checkbox; a select has 1 to %d options", MaxFields, MaxFieldRunes, MaxOptions), nil)
	ErrView     = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.view", "a folder's view is list, table, board or calendar", nil)
	ErrProperty = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.property",
		"a property is one of the folder's fields and holds what its kind holds", nil)
	ErrQuery    = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.query", fmt.Sprintf("a search is 1 to %d characters", MaxSearchRunes), nil)
	ErrReserved = errorx.NewWithCode(errorx.KindPermissionDenied, "cowork.reserved",
		"the trash and the bots' memory are kept by garam: they are not made, moved, renamed or deleted, "+
			"nothing is written in the memory here, and what is in the trash is restored before it is changed", nil)
	// ErrTrashed is the platform's refusal of a change of a page in the
	// trash.
	ErrTrashed     = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.trashed", "a page in the trash is restored before it is changed", nil)
	ErrUnknownNode = errorx.NewWithCode(errorx.KindNotFound, "cowork.unknown", "no such node", nil)
	ErrUnknownPath = errorx.NewWithCode(errorx.KindNotFound, "cowork.unknown_parent", "no folder at this path", nil)
	ErrTaken       = errorx.NewWithCode(errorx.KindAlreadyExists, "cowork.taken", "the folder holds a node of this name", nil)
	ErrNotTrashed  = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.not_trashed", "only a node in the trash is restored or deleted for good", nil)
	ErrNotFile     = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.not_file", "only a file node keeps a file", nil)
	ErrFileSize    = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.file_size",
		fmt.Sprintf("a file is at most %d MiB", MaxFileBytes>>20), map[string]string{"mib": strconv.Itoa(MaxFileBytes >> 20)})
	ErrNoFile = errorx.NewWithCode(errorx.KindNotFound, "cowork.no_file", "the file node has no file yet", nil)
)

// Field is one column of a drawer's children.
type Field struct {
	Name    string    `json:"name"`
	Kind    FieldKind `json:"kind"`
	Options []string  `json:"options,omitempty"`
}

// Drawer is what a drawer node says of its children: the fields their
// properties follow, the type and the template a new child takes where
// it names none, and how it shows them.
type Drawer struct {
	Fields      []Field  `json:"fields"`
	DefaultType NodeType `json:"defaultType"`
	Template    string   `json:"template"`
	View        View     `json:"view"`
}

// DefaultDrawer is the drawer a new drawer is when it says nothing of
// itself: no fields, pages, no template, a list.
func DefaultDrawer() Drawer {
	return Drawer{Fields: []Field{}, DefaultType: NodePage, View: ViewList}
}

// Properties are a node's values of its drawer's fields, by field name.
type Properties map[string]any

// Node is one node of a personal Cowork.
type Node struct {
	ID     string   `json:"id"`
	Path   string   `json:"path"`
	Parent string   `json:"parent"`
	Name   string   `json:"name"`
	Type   NodeType `json:"type"`
	// Reserved is set on the two drawers garam keeps.
	Reserved Reserved `json:"reserved,omitempty"`
	// Body is empty in a list and a search, which carry no body.
	Body       string     `json:"body"`
	Properties Properties `json:"properties"`
	// Drawer is set on a drawer and on nothing else.
	Drawer *Drawer `json:"drawer,omitempty"`
	// TrashedFrom is the path of the drawer it was in before it went to
	// the trash, empty for the top; set on what was deleted and on nothing
	// under it.
	TrashedFrom *string `json:"trashedFrom,omitempty"`
	// File is set on a file node that holds a file.
	File *FileInfo `json:"file,omitempty"`
	// Schedule is set on a schedule and Todo on a to-do, and neither on
	// anything else (ADR-0294).
	Schedule  *Schedule `json:"schedule,omitempty"`
	Todo      *Todo     `json:"todo,omitempty"`
	Author    string    `json:"author"`
	Editor    string    `json:"editor"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
}

// FileInfo is what a file node's file is.
type FileInfo struct {
	MediaType string `json:"mediaType"`
	Bytes     int    `json:"bytes"`
}

// NodeVersion is one version of a node.
type NodeVersion struct {
	Version    int        `json:"version"`
	Kind       string     `json:"kind"`
	Path       string     `json:"path"`
	Body       string     `json:"body"`
	Properties Properties `json:"properties"`
	Drawer     *Drawer    `json:"drawer,omitempty"`
	Schedule   *Schedule  `json:"schedule,omitempty"`
	Todo       *Todo      `json:"todo,omitempty"`
	Editor     string     `json:"editor"`
	At         time.Time  `json:"at"`
}

// The kinds of a node version: what made it.
const (
	VersionCreate  = "create"
	VersionEdit    = "edit"
	VersionMove    = "move"
	VersionTrash   = "trash"
	VersionRestore = "restore"
	VersionFile    = "file"
	// VersionRun is a bot's run recorded on a to-do (ADR-0294).
	VersionRun = "run"
)

// NodeDraft is a node to be made in the drawer at Parent.
type NodeDraft struct {
	// Key is the ID a new node takes, empty for one made for it.
	Key    string `json:"-"`
	Parent string `json:"parent"`
	Name   string `json:"name"`
	// Type is the drawer's default type where empty.
	Type NodeType `json:"type"`
	// Body is the drawer's template where nil.
	Body       *string    `json:"body"`
	Properties Properties `json:"properties"`
	// Drawer is what a new drawer says of its children, the default
	// drawer where nil.
	Drawer *Drawer `json:"drawer"`
	// Schedule is a new schedule's, from the next whole hour where nil;
	// Todo a new to-do's, planned and the owner's where nil.
	Schedule *Schedule `json:"schedule"`
	Todo     *Todo     `json:"todo"`
}

// NodeChange is a change to a node: each field that is set is changed.
// A body written over Version, an earlier version, is merged into what
// others wrote since.
type NodeChange struct {
	Body       *string    `json:"body"`
	Version    int        `json:"version"`
	Properties Properties `json:"properties"`
	Drawer     *Drawer    `json:"drawer"`
	// Schedule and Todo replace a schedule's or a to-do's own fields
	// whole; a to-do's runs are kept.
	Schedule *Schedule `json:"schedule"`
	Todo     *Todo     `json:"todo"`
}

// NodeMove names where a node goes: a drawer and the name it takes
// there, its own where empty.
type NodeMove struct {
	Parent string `json:"parent"`
	Name   string `json:"name"`
}

// NodeStore keeps a personal Cowork on this PC. Who writes is the
// caller's identity, a participant of the hub.
type NodeStore interface {
	// Children answers the nodes in the drawer at parent, empty for the
	// top, by name and without their bodies.
	Children(ctx context.Context, parent string) ([]Node, error)
	// Tree answers every node outside the trash and the bots' memory,
	// without their bodies, a drawer before what it holds.
	Tree(ctx context.Context) ([]Node, error)
	// Node answers a node with its body.
	Node(ctx context.Context, id string) (Node, error)
	CreateNode(ctx context.Context, author string, d NodeDraft) (Node, error)
	ChangeNode(ctx context.Context, editor, id string, c NodeChange) (Node, error)
	MoveNode(ctx context.Context, editor, id string, m NodeMove) (Node, error)
	// TrashNode moves a node and what it holds to the trash.
	TrashNode(ctx context.Context, editor, id string) (Node, error)
	// RestoreNode moves a node in the trash back to where it was, or to
	// the top where that drawer is gone.
	RestoreNode(ctx context.Context, editor, id string) (Node, error)
	// PurgeNode deletes for good a node in the trash and what it holds.
	PurgeNode(ctx context.Context, id string) error
	Versions(ctx context.Context, id string) ([]NodeVersion, error)
	Version(ctx context.Context, id string, version int) (NodeVersion, error)
	// Search answers the nodes under the path under, empty for the whole
	// space, whose name or body holds query, the latest change first.
	Search(ctx context.Context, under, query string) ([]Node, error)
	PutFile(ctx context.Context, editor, id string, data []byte) (Node, error)
	File(ctx context.Context, id string) (Node, []byte, error)
	// MySchedule answers the schedules outside the trash and the bots'
	// memory that are not over yet, the earliest first: every one of a
	// personal space is its owner's (ADR-0294).
	MySchedule(ctx context.Context) ([]Node, error)
	// MyTodos answers the to-dos outside the trash and the bots' memory
	// that are not done, the earliest due first and the undated last.
	MyTodos(ctx context.Context) ([]Node, error)
	// RecordRun records a run of bot on the to-do id assigned to it.
	RecordRun(ctx context.Context, bot, id string, r TodoRun) (Node, error)
	// Backlinks answers the nodes outside the trash and the bots' memory
	// whose body links the node id, by path, without their bodies
	// (ADR-0295).
	Backlinks(ctx context.Context, id string) ([]Node, error)
	MemoryStore
}

// MemoryStore keeps each bot's own drawer in the bots' memory, at
// MemoryOf its participant identifier, made the first time it is
// reached. A path it is given is in that drawer, empty for the drawer
// itself, and a node outside it answers as unknown (ADR-0295).
type MemoryStore interface {
	// Memory answers the nodes in the drawer at parent of the bot's
	// memory, by name and without their bodies, or those under it whose
	// name or body holds query where query is not empty.
	Memory(ctx context.Context, bot, parent, query string) ([]Node, error)
	MemoryNode(ctx context.Context, bot, id string) (Node, error)
	// Remember makes a node in the bot's memory, of which the bot is the
	// author.
	Remember(ctx context.Context, bot string, d NodeDraft) (Node, error)
	ChangeMemory(ctx context.Context, bot, id string, c NodeChange) (Node, error)
	// Forget deletes a node of the bot's memory and what it holds for
	// good: the memory has no trash.
	Forget(ctx context.Context, bot, id string) error
}

// Adopted is a page of a bot's memory brought to this PC from where it
// was kept, under the identifier it had there.
type Adopted struct {
	ID string
	// Under is the identifier of the adopted drawer it goes in, empty
	// for the bot's own.
	Under string
	Name  string
	Type  NodeType
	Body  string
	// Moved says it was adopted before.
	Moved bool
}

// ErrForgotten is a page adopted before that is held no more.
var ErrForgotten = errorx.New(errorx.KindNotFound, "the page was forgotten")

// ErrMissing is a page adopted before that is not held, with nothing
// that says it was forgotten here.
var ErrMissing = errorx.New(errorx.KindAborted, "the page adopted before is not here")

// MemoryAdopter takes over pages of a bot's memory.
type MemoryAdopter interface {
	// AdoptMemory writes a in the bot's memory, where it may be written
	// already. One whose copy here and there both changed since is
	// ErrConflict, and one adopted before and forgotten since is
	// ErrForgotten and written no more. One adopted before that is
	// missing without having been forgotten is ErrMissing.
	AdoptMemory(ctx context.Context, bot string, a Adopted) error
}

// NodeName checks a name the person gives a node.
func NodeName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > MaxNameRunes || strings.ContainsAny(s, "/\n\r\t") ||
		strings.HasPrefix(s, ".") || !text(s) {
		return "", ErrNodeName
	}
	return s, nil
}

// CleanPath checks a path a caller names: empty for the top, or names
// joined by "/". A reserved drawer's path is a path.
func CleanPath(p string) (string, error) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "", nil
	}
	if utf8.RuneCountInString(p) > 1000 {
		return "", ErrPath
	}
	for i, seg := range strings.Split(p, "/") {
		if i == 0 && ReservedPaths[seg] != "" {
			continue
		}
		if n, err := NodeName(seg); err != nil || n != seg {
			return "", ErrPath
		}
	}
	return p, nil
}

// Join is the path of name in the drawer at parent.
func Join(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

// Depth is how many names a path has.
func Depth(p string) int {
	if p == "" {
		return 0
	}
	return strings.Count(p, "/") + 1
}

// Within says whether p is under or at the path at.
func Within(p, at string) bool {
	return at == "" || p == at || strings.HasPrefix(p, at+"/")
}

// InTrash says whether a path is the trash or under it.
func InTrash(p string) bool { return Within(p, TrashPath) }

// InMemory says whether a path is the bots' memory or under it.
func InMemory(p string) bool { return Within(p, MemoryPath) }

// MemoryOf is the path of a bot's own drawer in the bots' memory.
func MemoryOf(bot string) string { return Join(MemoryPath, bot) }

// Reaches says whether a call that reaches the memory drawer reach,
// empty for none, reaches the path p: anything outside the bots'
// memory, and in it reach and what reach holds.
func Reaches(p, reach string) bool {
	return !InMemory(p) || reach != "" && Within(p, reach)
}

// CheckDrawerDepth refuses a drawer at path p whose own drawers reach
// height more below it (0 for a drawer holding none). The trash counts
// nothing.
func CheckDrawerDepth(p string, height int) error {
	if InTrash(p) {
		return nil
	}
	if Depth(p)+height > MaxDrawerDepth {
		return ErrDepth
	}
	return nil
}

// Valid checks a node type.
func (t NodeType) Valid() error {
	if !slices.Contains(NodeTypes, t) {
		return ErrNodeType
	}
	return nil
}

// Valid checks a drawer and answers it with its names trimmed and its
// defaults filled.
func (d Drawer) Valid() (Drawer, error) {
	if d.DefaultType == "" {
		d.DefaultType = NodePage
	}
	if err := d.DefaultType.Valid(); err != nil {
		return Drawer{}, err
	}
	if d.View == "" {
		d.View = ViewList
	}
	if !slices.Contains(Views, d.View) {
		return Drawer{}, ErrView
	}
	if err := BodyOf(d.DefaultType, d.Template); err != nil {
		return Drawer{}, err
	}
	if len(d.Fields) > MaxFields {
		return Drawer{}, ErrField
	}
	fields := make([]Field, 0, len(d.Fields))
	seen := map[string]bool{}
	for _, f := range d.Fields {
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" || utf8.RuneCountInString(f.Name) > MaxFieldRunes || !text(f.Name) || seen[f.Name] ||
			!slices.Contains(FieldKinds, f.Kind) {
			return Drawer{}, ErrField
		}
		seen[f.Name] = true
		if f.Kind == FieldSelect {
			if len(f.Options) == 0 || len(f.Options) > MaxOptions {
				return Drawer{}, ErrField
			}
			for _, o := range f.Options {
				if o == "" || utf8.RuneCountInString(o) > MaxOptionRunes || !text(o) {
					return Drawer{}, ErrField
				}
			}
		} else if len(f.Options) > 0 {
			return Drawer{}, ErrField
		}
		fields = append(fields, f)
	}
	d.Fields = fields
	return d, nil
}

// field is the drawer's field of that name.
func (d Drawer) field(name string) (Field, bool) {
	i := slices.IndexFunc(d.Fields, func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return d.Fields[i], true
}

// Check refuses properties that name no field of the drawer or hold
// what their field does not. A nil drawer, the top's, has no fields.
func (d *Drawer) Check(p Properties) error {
	for k, v := range p {
		if d == nil {
			return ErrProperty
		}
		f, ok := d.field(k)
		if !ok || !f.holds(v) {
			return ErrProperty
		}
	}
	return nil
}

// Fit keeps the properties the drawer's fields hold and drops the rest,
// for a node moved into it or a drawer whose fields changed.
func (d *Drawer) Fit(p Properties) Properties {
	out := Properties{}
	if d == nil {
		return out
	}
	for k, v := range p {
		if f, ok := d.field(k); ok && f.holds(v) {
			out[k] = v
		}
	}
	return out
}

// holds says whether a value decoded from JSON is one the field keeps.
// A null is no value, and a field without one is absent rather than
// null, so null is refused.
func (f Field) holds(v any) bool {
	switch f.Kind {
	case FieldText:
		s, ok := v.(string)
		return ok && utf8.RuneCountInString(s) <= MaxTextRunes && text(s)
	case FieldNumber:
		n, ok := number(v)
		return ok && !math.IsNaN(n) && !math.IsInf(n, 0)
	case FieldDate:
		s, ok := v.(string)
		if !ok {
			return false
		}
		if _, err := time.Parse(time.DateOnly, s); err == nil {
			return true
		}
		_, err := time.Parse(time.RFC3339, s)
		return err == nil
	case FieldPerson:
		// A person of a personal Cowork is a participant of the hub,
		// named by its ID (an organization's names a GRN).
		s, ok := v.(string)
		return ok && s != "" && utf8.RuneCountInString(s) <= MaxPersonRunes && text(s)
	case FieldSelect:
		s, ok := v.(string)
		return ok && slices.Contains(f.Options, s)
	case FieldCheckbox:
		_, ok := v.(bool)
		return ok
	}
	return false
}

// number reads a JSON number, which arrives as a float64 or, from a
// decoder that keeps numbers, a json.Number.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// BodyOf checks a body for a node of type t: a file keeps none, a
// canvas is a canvas, and the rest are markdown.
func BodyOf(t NodeType, body string) error {
	switch t {
	case NodeFile:
		if body != "" {
			return ErrNodeBody
		}
		return nil
	case NodeCanvas:
		if body == "" {
			return nil
		}
		if err := validContent(body); err != nil {
			return err
		}
		return validFormat(FormatCanvas, body)
	}
	return validContent(body)
}

// Prepare checks a draft author wrote at now against the drawer it goes
// into, whose drawer is in, and answers it with the defaults filled: the
// drawer's type and its template as body, a new drawer's own default
// drawer, and a new schedule's or to-do's own fields.
func (d NodeDraft) Prepare(in *Drawer, author string, now time.Time) (NodeDraft, error) {
	name, err := NodeName(d.Name)
	if err != nil {
		return NodeDraft{}, err
	}
	d.Name = name
	if d.Type == "" {
		d.Type = NodePage
		if in != nil {
			d.Type = in.DefaultType
		}
	}
	if err := d.Type.Valid(); err != nil {
		return NodeDraft{}, err
	}
	if d.Body == nil {
		body := ""
		if in != nil && in.DefaultType == d.Type {
			body = in.Template
		}
		d.Body = &body
	}
	if err := BodyOf(d.Type, *d.Body); err != nil {
		return NodeDraft{}, err
	}
	if d.Properties == nil {
		d.Properties = Properties{}
	}
	if err := in.Check(d.Properties); err != nil {
		return NodeDraft{}, err
	}
	switch {
	case d.Type == NodeDrawer && d.Drawer == nil:
		dr := DefaultDrawer()
		d.Drawer = &dr
	case d.Type == NodeDrawer:
		dr, err := d.Drawer.Valid()
		if err != nil {
			return NodeDraft{}, err
		}
		d.Drawer = &dr
	case d.Drawer != nil:
		return NodeDraft{}, ErrNotDrawer
	}
	if err := d.prepareItem(author, now); err != nil {
		return NodeDraft{}, err
	}
	return d, nil
}

// ApplyNode answers cur with c applied by editor, its drawer being in,
// and whether anything changed. old answers what a version of its body
// said, for a body written over an earlier version.
func ApplyNode(cur Node, in *Drawer, editor string, c NodeChange, old func(version int) (string, error)) (Node, error) {
	if cur.Reserved != "" || InTrash(cur.Path) {
		return Node{}, ErrReserved
	}
	next := cur
	changed := false
	if c.Body != nil {
		merged := *c.Body
		if c.Version != 0 && c.Version != cur.Version {
			if c.Version < 0 || c.Version > cur.Version {
				return Node{}, ErrUnknownVersion
			}
			base, err := old(c.Version)
			if err != nil {
				return Node{}, err
			}
			var ok bool
			if merged, ok = rebase(base, merged, cur.Body); !ok {
				return Node{}, ErrConflict
			}
		}
		if merged != cur.Body {
			if err := BodyOf(cur.Type, merged); err != nil {
				return Node{}, err
			}
			next.Body, changed = merged, true
		}
	}
	if c.Properties != nil {
		if err := in.Check(c.Properties); err != nil {
			return Node{}, err
		}
		if !sameJSON(c.Properties, cur.Properties) {
			next.Properties, changed = c.Properties, true
		}
	}
	if c.Drawer != nil {
		if cur.Type != NodeDrawer {
			return Node{}, ErrNotDrawer
		}
		dr, err := c.Drawer.Valid()
		if err != nil {
			return Node{}, err
		}
		if !sameJSON(dr, cur.Drawer) {
			next.Drawer, changed = &dr, true
		}
	}
	itemChanged, err := applyItem(&next, editor, c)
	if err != nil {
		return Node{}, err
	}
	if !changed && !itemChanged {
		return Node{}, ErrNoChange
	}
	next.Editor = editor
	next.Version = cur.Version + 1
	return next, nil
}

// sameJSON says whether two values encode alike, which is how they are
// kept.
func sameJSON(a, b any) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(x) == string(y)
}

// Query checks a search.
func Query(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > MaxSearchRunes || !text(s) {
		return "", ErrQuery
	}
	return s, nil
}
