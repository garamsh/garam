package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// Cowork is what the tools do with a Cowork as the bot that called
// (ADR-0295): the owner's personal Cowork on this PC for a bot of the
// owner's, and its organization's on the platform for a bot registered
// with one, where the platform decides what the bot's delegated token
// may. Each node a bot writes records the bot as its editor.
type Cowork interface {
	// Self answers how the Cowork names the bot: what a mention of it
	// and a person field naming it hold.
	Self(ctx context.Context, bot string) (string, error)
	// Children answers the nodes in the drawer at parent, empty for the
	// top, without their bodies.
	Children(ctx context.Context, bot, parent string) ([]document.Node, error)
	Node(ctx context.Context, bot, id string) (document.Node, error)
	// Search answers the nodes under the path under, empty for the whole
	// Cowork, whose name or body holds query.
	Search(ctx context.Context, bot, under, query string) ([]document.Node, error)
	// Backlinks answers the nodes whose body links the node id.
	Backlinks(ctx context.Context, bot, id string) ([]document.Node, error)
	Create(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error)
	Change(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error)
	// Memory and what follows reach the bot's own drawer in the bots'
	// memory, which no other bot reaches: a path is one in that drawer.
	Memory(ctx context.Context, bot, parent, query string) ([]document.Node, error)
	MemoryNode(ctx context.Context, bot, id string) (document.Node, error)
	Remember(ctx context.Context, bot string, d document.NodeDraft) (document.Node, error)
	ChangeMemory(ctx context.Context, bot, id string, c document.NodeChange) (document.Node, error)
	Forget(ctx context.Context, bot, id string) error
}

// Coworks is the two Cowork a bot works in: Personal for a bot of the
// owner's, Organization for a bot registered with an organization.
type Coworks struct {
	Personal     Cowork
	Organization Cowork
}

// The names of the Cowork's tools.
const (
	FindInCowork      = "find_in_cowork"
	ReadNode          = "read_node"
	CreatePage        = "create_page"
	EditNode          = "edit_node"
	ScheduleMeeting   = "schedule_meeting"
	AddTodo           = "add_todo"
	AssignTodo        = "assign_todo"
	FinishTodo        = "finish_todo"
	WriteMeetingNotes = "write_meeting_notes"
	PostInRoom        = "post_in_room"
	Recall            = "recall"
	ReadMemory        = "read_memory"
	Remember          = "remember"
	ReviseMemory      = "revise_memory"
	Forget            = "forget"
)

// followed is how many links and how many backlinks read_node reads
// whole when asked to follow them, and followedRunes how much of each
// body it shows, so the answer fits what the daemon carries.
const (
	followed      = 5
	followedRunes = 2000
)

// references says how a body refers to a node and to someone, which
// the tools that write a body tell a model.
const references = "In a body, link a node as [its name](node:<id>) and mention someone as " +
	"[@their name](person:<id>); a mention or a person field that newly names a bot wakes it."

// placed is the arguments that place a new node.
const placed = `"parent":{"type":"string","description":"The path of the drawer it goes in, names joined by /; the top where left out"},` +
	`"name":{"type":"string","description":"Its name, unique in its drawer, with no / and not starting with ."},` +
	`"body":{"type":"string","description":"Its markdown body; the drawer's template where left out"},` +
	`"properties":{"type":"object","description":"Its values of its drawer's fields, by field name"}`

var coworkTools = [...]Tool{
	{
		Name: FindInCowork,
		Description: "Find nodes in the Cowork, answered as markdown: with a query, the nodes under a drawer whose " +
			"name or body holds it, the latest change first; without one, what the drawer holds. Each is " +
			"listed as a link with its type and path; read one with read_node. The bots' memory is not searched.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"query":{"type":"string","description":"What to look for"},` +
			`"under":{"type":"string","description":"The path of the drawer to look in, names joined by /; the whole Cowork where left out"}},` +
			`"additionalProperties":false}`),
	},
	{
		Name: ReadNode,
		Description: "Read one node of the Cowork as markdown: its type, path, properties and body, the nodes it " +
			"links, the nodes that link it, and what a drawer holds and its fields. With follow, the bodies " +
			"of the first linked and linking nodes too.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The node's id, from find_in_cowork or a link"},` +
			`"follow":{"type":"boolean","description":"Read the linked and linking nodes' bodies too"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name:        CreatePage,
		Description: "Create a page in the Cowork. " + references,
		Schema: json.RawMessage(`{"type":"object","properties":{` + placed + `},` +
			`"required":["name"],"additionalProperties":false}`),
	},
	{
		Name: EditNode,
		Description: "Change a node's body or properties. A body replaces it in full; written over the version " +
			"you read, it is merged with what others wrote since. Properties you give replace those values, " +
			"null removes one, and the rest stay. " + references,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The node's id"},` +
			`"body":{"type":"string","description":"Its new body, in full"},` +
			`"version":{"type":"integer","description":"The version you read the body at, from read_node"},` +
			`"properties":{"type":"object","description":"Values of its drawer's fields to set, by field name"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: ScheduleMeeting,
		Description: "Schedule a meeting: a schedule node with its start, end and attendees. Where start is " +
			"left out, a date field of its drawer holding a time of day is when it starts, else the next whole " +
			"hour. Each bot it is for, an attendee or one a person field names, is woken when it starts. " + references,
		Schema: json.RawMessage(`{"type":"object","properties":{` + placed + `,` +
			`"start":{"type":"string","description":"When it starts, in RFC 3339 (2026-12-14T10:00:00+09:00)"},` +
			`"end":{"type":"string","description":"When it ends, in RFC 3339; not before start"},` +
			`"attendees":{"type":"array","items":{"type":"string"},"description":"Whom it is for, each by the id a mention of them holds; me for you"}},` +
			`"required":["name"],"additionalProperties":false}`),
	},
	{
		Name: AddTodo,
		Description: "Add a to-do: a todo node, planned, with whom it is assigned to and when it is due. " +
			"The one it is assigned to answers for it; you do, where it is assigned to no one. " + references,
		Schema: json.RawMessage(`{"type":"object","properties":{` + placed + `,` +
			`"assignee":{"type":"string","description":"Whom it is assigned to, by the id a mention of them holds; me for you"},` +
			`"due":{"type":"string","description":"The day it is due, YYYY-MM-DD"}},` +
			`"required":["name"],"additionalProperties":false}`),
	},
	{
		Name: AssignTodo,
		Description: "Assign a to-do to someone, which wakes them if they are a bot; its drawer's person field, " +
			"where it has one, names them too.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The to-do's id"},` +
			`"who":{"type":"string","description":"Whom to assign it to, by the id a mention of them holds; me for you"},` +
			`"field":{"type":"string","description":"The person field to set as well; the drawer's first one where left out"}},` +
			`"required":["id","who"],"additionalProperties":false}`),
	},
	{
		Name: FinishTodo,
		Description: "Mark a to-do done: its status is done, and a checkbox field is ticked, or a select field " +
			"takes its done option; where its drawer has neither, each open box of its body's checklist is ticked.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The to-do's id"},` +
			`"field":{"type":"string","description":"The field that says it is done; the drawer's first checkbox, ` +
			`or else its first select with a done option, where left out"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name:        WriteMeetingNotes,
		Description: "Write notes into a meeting: they are added under a Notes heading at the end of its body. " + references,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The meeting's id"},` +
			`"notes":{"type":"string","description":"The notes, in markdown"}},` +
			`"required":["id","notes"],"additionalProperties":false}`),
	},
	{
		Name:        PostInRoom,
		Description: "Post in a chat room: what you say is added at the end of the room's body, as yours. " + references,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The chat room's id"},` +
			`"text":{"type":"string","description":"What to say"}},` +
			`"required":["id","text"],"additionalProperties":false}`),
	},
	{
		Name: Recall,
		Description: "Look in your own memory, a drawer of the Cowork only you write and your owner reads, " +
			"answered as markdown: with a query, what holds it; without one, what the drawer at parent holds.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"query":{"type":"string","description":"What to look for"},` +
			`"parent":{"type":"string","description":"The path of a drawer in your memory; your memory's top where left out"}},` +
			`"additionalProperties":false}`),
	},
	{
		Name:        ReadMemory,
		Description: "Read one node of your memory as markdown.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The node's id, from recall"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name:        Remember,
		Description: "Keep something in your memory: a page, or a drawer to keep pages in.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"parent":{"type":"string","description":"The path of a drawer in your memory; your memory's top where left out"},` +
			`"name":{"type":"string","description":"Its name, unique in its drawer"},` +
			`"body":{"type":"string","description":"What to keep, in markdown"},` +
			`"drawer":{"type":"boolean","description":"Make a drawer rather than a page"}},` +
			`"required":["name"],"additionalProperties":false}`),
	},
	{
		Name:        ReviseMemory,
		Description: "Change what a node of your memory says; the body replaces it in full.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The node's id, from recall"},` +
			`"body":{"type":"string","description":"Its new body, in full"}},` +
			`"required":["id","body"],"additionalProperties":false}`),
	},
	{
		Name:        Forget,
		Description: "Delete a node of your memory, and what a drawer holds, for good.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The node's id, from recall"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
}

// isCoworkTool says whether name is one of coworkTools.
func isCoworkTool(name string) bool {
	return slices.ContainsFunc(coworkTools[:], func(t Tool) bool { return t.Name == name })
}

// markdown is an answer that is markdown, carried as text alone.
type markdown string

// errNoCowork is a Cowork the hub does not reach.
var errNoCowork = errors.New("the hub reaches no Cowork for you")

// coworkOf answers the Cowork bot works in: its organization's where it
// is registered with one, else the owner's own.
func (s *service) coworkOf(limited bool) (Cowork, error) {
	c := s.coworks.Personal
	if limited {
		c = s.coworks.Organization
	}
	if c == nil {
		return nil, errNoCowork
	}
	return c, nil
}

// callCowork answers a call of one of the Cowork's tools.
func (s *service) callCowork(ctx context.Context, c Call, limited bool) (any, error) {
	w, err := s.coworkOf(limited)
	if err != nil {
		return nil, err
	}
	a := coworkCall{service: s, cowork: w, call: c, personal: !limited}
	switch c.Name {
	case FindInCowork:
		return a.find(ctx)
	case ReadNode:
		return a.read(ctx)
	case CreatePage:
		return a.create(ctx, document.NodePage)
	case ScheduleMeeting:
		return a.create(ctx, document.NodeSchedule)
	case AddTodo:
		return a.create(ctx, document.NodeTodo)
	case EditNode:
		return a.edit(ctx)
	case AssignTodo:
		return a.assign(ctx)
	case FinishTodo:
		return a.finish(ctx)
	case WriteMeetingNotes:
		return a.append(ctx, document.NodeSchedule)
	case PostInRoom:
		return a.append(ctx, document.NodeChatRoom)
	case Recall:
		return a.recall(ctx)
	case ReadMemory:
		return a.readMemory(ctx)
	case Remember:
		return a.remember(ctx)
	case ReviseMemory:
		return a.revise(ctx)
	case Forget:
		return a.forget(ctx)
	}
	return nil, fmt.Errorf("the hub serves no tool %q", c.Name)
}

// coworkCall is one call of a Cowork tool.
type coworkCall struct {
	service *service
	cowork  Cowork
	call    Call
	// personal says the Cowork is the owner's on this PC, whose writes
	// the hub wakes the bots of; the platform wakes its own.
	personal bool
}

type findArguments struct {
	Query string `json:"query"`
	Under string `json:"under"`
}

func (a coworkCall) find(ctx context.Context) (any, error) {
	var args findArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	var (
		nodes []document.Node
		err   error
		title string
	)
	where := "the top"
	if args.Under != "" {
		where = args.Under
	}
	if args.Query != "" {
		nodes, err = a.cowork.Search(ctx, a.call.Bot, args.Under, args.Query)
		title = fmt.Sprintf("# Found %q under %s", args.Query, where)
	} else {
		nodes, err = a.cowork.Children(ctx, a.call.Bot, args.Under)
		title = "# In " + where
	}
	if err != nil {
		return nil, err
	}
	return markdown(nodeList(title, nodes)), nil
}

// nodeList is nodes as a markdown list under title.
func nodeList(title string, nodes []document.Node) string {
	var b strings.Builder
	b.WriteString(title + "\n\n")
	if len(nodes) == 0 {
		b.WriteString("Nothing.\n")
	}
	for _, n := range nodes {
		b.WriteString("- " + linkLine(n) + "\n")
	}
	return b.String()
}

// linkLine is a node as a line of a list: a link to it, its type and
// its path.
func linkLine(n document.Node) string {
	return fmt.Sprintf("[%s](node:%s) · %s · %s", n.Name, n.ID, n.Type, n.Path)
}

type readNodeArguments struct {
	ID     string `json:"id"`
	Follow bool   `json:"follow"`
}

func (a coworkCall) read(ctx context.Context) (any, error) {
	var args readNodeArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	n, err := a.cowork.Node(ctx, a.call.Bot, args.ID)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(written(n))
	var linked []document.Node
	for _, id := range document.Links(n.Body) {
		// A link to what the bot does not reach is left out.
		if one, err := a.cowork.Node(ctx, a.call.Bot, id); err == nil {
			linked = append(linked, one)
		}
	}
	section(&b, "Links", linked, args.Follow)
	back, err := a.cowork.Backlinks(ctx, a.call.Bot, n.ID)
	if err != nil {
		return nil, err
	}
	var linking []document.Node
	for _, one := range back {
		if args.Follow && len(linking) < followed {
			if whole, err := a.cowork.Node(ctx, a.call.Bot, one.ID); err == nil {
				one = whole
			}
		}
		linking = append(linking, one)
	}
	section(&b, "Backlinks", linking, args.Follow)
	if n.Type == document.NodeDrawer {
		held, err := a.cowork.Children(ctx, a.call.Bot, n.Path)
		if err != nil {
			return nil, err
		}
		section(&b, "Holds", held, false)
	}
	return markdown(b.String()), nil
}

// written is a node as markdown: what it is, its properties, a drawer's
// fields, and its body.
func written(n document.Node) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n- id: %s\n- type: %s\n- path: %s\n- version: %d\n- author: %s\n- editor: %s\n- changed: %s\n",
		n.Name, n.ID, n.Type, n.Path, n.Version, n.Author, n.Editor, n.ChangedAt.Format(time.RFC3339))
	for _, k := range slices.Sorted(maps.Keys(n.Properties)) {
		v, _ := json.Marshal(n.Properties[k])
		fmt.Fprintf(&b, "- %s: %s\n", k, v)
	}
	if n.Drawer != nil {
		fields := make([]string, 0, len(n.Drawer.Fields))
		for _, f := range n.Drawer.Fields {
			field := f.Name + " (" + string(f.Kind)
			if len(f.Options) > 0 {
				field += ": " + strings.Join(f.Options, ", ")
			}
			fields = append(fields, field+")")
		}
		fmt.Fprintf(&b, "- fields: %s\n- default type: %s\n", strings.Join(fields, "; "), n.Drawer.DefaultType)
	}
	if n.Body != "" {
		b.WriteString("\n" + n.Body + "\n")
	}
	return b.String()
}

// section adds a list of nodes under heading, with the first bodies
// where whole.
func section(b *strings.Builder, heading string, nodes []document.Node, whole bool) {
	if len(nodes) == 0 {
		return
	}
	b.WriteString("\n## " + heading + "\n\n")
	for _, n := range nodes {
		b.WriteString("- " + linkLine(n) + "\n")
	}
	if !whole {
		return
	}
	for _, n := range nodes[:min(len(nodes), followed)] {
		body := []rune(n.Body)
		if len(body) > followedRunes {
			body = append(body[:followedRunes], []rune("…")...)
		}
		fmt.Fprintf(b, "\n### %s\n\n%s\n", n.Name, string(body))
	}
}

type placedArguments struct {
	Parent     string              `json:"parent"`
	Name       string              `json:"name"`
	Body       *string             `json:"body"`
	Properties document.Properties `json:"properties"`
	// A meeting's fixed fields (ADR-0294).
	Start     *time.Time `json:"start"`
	End       *time.Time `json:"end"`
	Attendees []string   `json:"attendees"`
	// A to-do's fixed fields (ADR-0294).
	Assignee string `json:"assignee"`
	Due      string `json:"due"`
}

// done is what a write is answered: the node as the Cowork keeps it,
// and the bots the hub woke.
type done struct {
	ID      string   `json:"id"`
	Path    string   `json:"path"`
	Type    string   `json:"type"`
	Version int      `json:"version"`
	Woke    []string `json:"woke,omitempty"`
}

func (a coworkCall) create(ctx context.Context, kind document.NodeType) (any, error) {
	var args placedArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	d := document.NodeDraft{Parent: args.Parent, Name: args.Name, Type: kind, Body: args.Body, Properties: args.Properties}
	switch kind {
	case document.NodeSchedule:
		s, err := a.schedule(ctx, args)
		if err != nil {
			return nil, err
		}
		d.Schedule = s
	case document.NodeTodo:
		who, err := a.who(ctx, args.Assignee)
		if err != nil {
			return nil, err
		}
		d.Todo = &document.Todo{Assignee: who, Due: args.Due}
	}
	n, err := a.cowork.Create(ctx, a.call.Bot, d)
	if err != nil {
		return nil, err
	}
	return a.wrote(ctx, nil, n), nil
}

// schedule answers a new meeting's fixed fields: the start given, else
// the time of day its properties hold, else none, for the store's
// default.
func (a coworkCall) schedule(ctx context.Context, args placedArguments) (*document.Schedule, error) {
	start := args.Start
	if start == nil {
		if at, ok := document.Starts(document.Node{Type: document.NodeSchedule, Properties: args.Properties}); ok {
			start = &at
		}
	}
	if start == nil && args.End == nil && len(args.Attendees) == 0 {
		return nil, nil
	}
	if start == nil {
		return nil, errors.New("a meeting with an end or attendees needs its start")
	}
	attendees := make([]string, 0, len(args.Attendees))
	for _, one := range args.Attendees {
		who, err := a.who(ctx, one)
		if err != nil {
			return nil, err
		}
		attendees = append(attendees, who)
	}
	return &document.Schedule{Start: *start, End: args.End, Attendees: attendees}, nil
}

// who answers how the Cowork names whom a call names: the bot itself
// for me.
func (a coworkCall) who(ctx context.Context, named string) (string, error) {
	if named == "me" {
		return a.cowork.Self(ctx, a.call.Bot)
	}
	return named, nil
}

// todoOf answers n's fixed to-do fields, to change.
func todoOf(n document.Node) document.Todo {
	if n.Todo == nil {
		return document.Todo{}
	}
	return *n.Todo
}

// wrote answers a write, waking on the personal Cowork the bots it
// newly calls on.
func (a coworkCall) wrote(ctx context.Context, before *document.Node, n document.Node) done {
	out := done{ID: n.ID, Path: n.Path, Type: string(n.Type), Version: n.Version}
	if a.personal {
		out.Woke = WakePersonal(ctx, a.service.messages, a.service.participants, a.call.Bot, a.call.Task, n,
			document.Wakes(before, n))
	}
	return out
}

type editArguments struct {
	ID         string         `json:"id"`
	Body       *string        `json:"body"`
	Version    int            `json:"version"`
	Properties map[string]any `json:"properties"`
}

// merged is cur with set's values, a null one removing its key.
func merged(cur document.Properties, set map[string]any) document.Properties {
	out := document.Properties{}
	maps.Copy(out, cur)
	for k, v := range set {
		if v == nil {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	return out
}

func (a coworkCall) edit(ctx context.Context) (any, error) {
	var args editArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	cur, err := a.cowork.Node(ctx, a.call.Bot, args.ID)
	if err != nil {
		return nil, err
	}
	change := document.NodeChange{Body: args.Body, Version: args.Version}
	if args.Body != nil && change.Version == 0 {
		change.Version = cur.Version
	}
	if args.Properties != nil {
		change.Properties = merged(cur.Properties, args.Properties)
	}
	return a.change(ctx, cur, change)
}

// change writes c over cur and answers it.
func (a coworkCall) change(ctx context.Context, cur document.Node, c document.NodeChange) (any, error) {
	n, err := a.cowork.Change(ctx, a.call.Bot, cur.ID, c)
	if err != nil {
		return nil, err
	}
	return a.wrote(ctx, &cur, n), nil
}

// drawerOf answers the drawer n is in, whose fields its properties
// follow.
func (a coworkCall) drawerOf(ctx context.Context, n document.Node) (document.Drawer, error) {
	if n.Parent == "" {
		return document.Drawer{}, errors.New("a node at the top has no fields")
	}
	up := ""
	if i := strings.LastIndex(n.Parent, "/"); i >= 0 {
		up = n.Parent[:i]
	}
	siblings, err := a.cowork.Children(ctx, a.call.Bot, up)
	if err != nil {
		return document.Drawer{}, err
	}
	for _, d := range siblings {
		if d.Path == n.Parent && d.Drawer != nil {
			return *d.Drawer, nil
		}
	}
	return document.Drawer{}, fmt.Errorf("the drawer %q is not read", n.Parent)
}

// todo reads the to-do id and the drawer it is in.
func (a coworkCall) todo(ctx context.Context, id string) (document.Node, document.Drawer, error) {
	n, err := a.cowork.Node(ctx, a.call.Bot, id)
	if err != nil {
		return document.Node{}, document.Drawer{}, err
	}
	if n.Type != document.NodeTodo {
		return document.Node{}, document.Drawer{}, fmt.Errorf("%q is a %s, not a to-do", n.Name, n.Type)
	}
	if n.Parent == "" {
		return n, document.Drawer{}, nil
	}
	d, err := a.drawerOf(ctx, n)
	return n, d, err
}

// fieldOf answers the field named name, or the first of kind where name
// is empty.
func fieldOf(d document.Drawer, name string, kinds ...document.FieldKind) (document.Field, bool) {
	for _, f := range d.Fields {
		if name != "" && f.Name == name || name == "" && slices.Contains(kinds, f.Kind) {
			return f, true
		}
	}
	return document.Field{}, false
}

type assignArguments struct {
	ID    string `json:"id"`
	Who   string `json:"who"`
	Field string `json:"field"`
}

func (a coworkCall) assign(ctx context.Context) (any, error) {
	var args assignArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	n, d, err := a.todo(ctx, args.ID)
	if err != nil {
		return nil, err
	}
	f, ok := fieldOf(d, args.Field, document.FieldPerson)
	if args.Field != "" && (!ok || f.Kind != document.FieldPerson) {
		return nil, fmt.Errorf("the to-do's drawer has no person field %q", args.Field)
	}
	who, err := a.who(ctx, args.Who)
	if err != nil {
		return nil, err
	}
	t := todoOf(n)
	t.Assignee = who
	// The accountable follows the new assignee where the write names
	// none (ADR-0336), so the old answer goes and Prepare fills the
	// default.
	t.Accountable = ""
	c := document.NodeChange{Todo: &t}
	if ok {
		c.Properties = merged(n.Properties, map[string]any{f.Name: who})
	}
	return a.change(ctx, n, c)
}

// doneOptions are the options of a select field that say a to-do is
// done, in any case.
var doneOptions = []string{"done", "finished", "complete", "completed", "closed"}

// doneOption answers f's option that says done.
func doneOption(f document.Field) (string, bool) {
	for _, o := range f.Options {
		if slices.Contains(doneOptions, strings.ToLower(o)) {
			return o, true
		}
	}
	return "", false
}

type finishArguments struct {
	ID    string `json:"id"`
	Field string `json:"field"`
}

func (a coworkCall) finish(ctx context.Context) (any, error) {
	var args finishArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	n, d, err := a.todo(ctx, args.ID)
	if err != nil {
		return nil, err
	}
	f, ok := fieldOf(d, args.Field, document.FieldCheckbox)
	if !ok && args.Field == "" {
		for _, one := range d.Fields {
			if _, has := doneOption(one); one.Kind == document.FieldSelect && has {
				f, ok = one, true
				break
			}
		}
	}
	t := todoOf(n)
	t.Status = document.TodoDone
	c := document.NodeChange{Todo: &t}
	switch {
	case ok && f.Kind == document.FieldCheckbox:
		c.Properties = merged(n.Properties, map[string]any{f.Name: true})
	case ok && f.Kind == document.FieldSelect:
		option, has := doneOption(f)
		if !has {
			return nil, fmt.Errorf("the field %q has no option that says done", f.Name)
		}
		c.Properties = merged(n.Properties, map[string]any{f.Name: option})
	case ok || args.Field != "":
		return nil, fmt.Errorf("the field %q does not say whether the to-do is done", args.Field)
	case strings.Contains(n.Body, "- [ ]"):
		body := strings.ReplaceAll(n.Body, "- [ ]", "- [x]")
		c.Body, c.Version = &body, n.Version
	}
	return a.change(ctx, n, c)
}

type appendArguments struct {
	ID    string `json:"id"`
	Notes string `json:"notes"`
	Text  string `json:"text"`
}

// append adds to the end of a meeting's or a chat room's body.
func (a coworkCall) append(ctx context.Context, kind document.NodeType) (any, error) {
	var args appendArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	n, err := a.cowork.Node(ctx, a.call.Bot, args.ID)
	if err != nil {
		return nil, err
	}
	if n.Type != kind {
		return nil, fmt.Errorf("%q is a %s, not a %s", n.Name, n.Type, kind)
	}
	added := args.Notes
	if kind == document.NodeSchedule {
		if !strings.Contains(n.Body, "## Notes") {
			added = "## Notes\n\n" + added
		}
	} else {
		self, err := a.cowork.Self(ctx, a.call.Bot)
		if err != nil {
			return nil, err
		}
		added = fmt.Sprintf("[@%s](person:%s): %s", a.call.Bot, self, args.Text)
	}
	body := strings.TrimRight(n.Body, "\n")
	if body != "" {
		body += "\n\n"
	}
	body += added + "\n"
	return a.change(ctx, n, document.NodeChange{Body: &body, Version: n.Version})
}

type recallArguments struct {
	Query  string `json:"query"`
	Parent string `json:"parent"`
}

func (a coworkCall) recall(ctx context.Context) (any, error) {
	var args recallArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	nodes, err := a.cowork.Memory(ctx, a.call.Bot, args.Parent, args.Query)
	if err != nil {
		return nil, err
	}
	title := "# Your memory"
	if args.Query != "" {
		title = fmt.Sprintf("# %q in your memory", args.Query)
	}
	return markdown(nodeList(title, nodes)), nil
}

func (a coworkCall) readMemory(ctx context.Context) (any, error) {
	var args idArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	n, err := a.cowork.MemoryNode(ctx, a.call.Bot, args.ID)
	if err != nil {
		return nil, err
	}
	return markdown(written(n)), nil
}

type rememberArguments struct {
	Parent string  `json:"parent"`
	Name   string  `json:"name"`
	Body   *string `json:"body"`
	Drawer bool    `json:"drawer"`
}

func (a coworkCall) remember(ctx context.Context) (any, error) {
	var args rememberArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	kind := document.NodePage
	if args.Drawer {
		kind = document.NodeDrawer
	}
	n, err := a.cowork.Remember(ctx, a.call.Bot, document.NodeDraft{Parent: args.Parent, Name: args.Name, Type: kind, Body: args.Body})
	if err != nil {
		return nil, err
	}
	return done{ID: n.ID, Path: n.Path, Type: string(n.Type), Version: n.Version}, nil
}

type reviseArguments struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

func (a coworkCall) revise(ctx context.Context) (any, error) {
	var args reviseArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	n, err := a.cowork.ChangeMemory(ctx, a.call.Bot, args.ID, document.NodeChange{Body: &args.Body})
	if err != nil {
		return nil, err
	}
	return done{ID: n.ID, Path: n.Path, Type: string(n.Type), Version: n.Version}, nil
}

func (a coworkCall) forget(ctx context.Context) (any, error) {
	var args idArguments
	if err := arguments(a.call, &args); err != nil {
		return nil, err
	}
	if err := a.cowork.Forget(ctx, a.call.Bot, args.ID); err != nil {
		return nil, err
	}
	return map[string]string{"forgotten": args.ID}, nil
}
