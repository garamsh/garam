package hubtool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// How many links and how many backlinks read_node reads whole when asked to follow them, and how much of each
// body it shows, so the answer fits what a place carries.
const (
	followed      = 5
	followedRunes = 2000
	// linksRead is how many of the nodes a body links read_node reads, each a read of its own.
	linksRead = 50
)

// reference is a markdown link whose target is a node or a person, as every Cowork writes them.
var reference = regexp.MustCompile(`\[([^\]\n]*)\]\((node|person):([^)\s]+)\)`)

func references(body, scheme string) []string {
	out := []string{}
	for _, m := range reference.FindAllStringSubmatch(body, -1) {
		if m[2] == scheme && !slices.Contains(out, m[3]) {
			out = append(out, m[3])
		}
	}
	return out
}

// Mentions answers the people and bots a body mentions, in the order they first stand.
func Mentions(body string) []string { return references(body, "person") }

// coworkCall is one call of a Cowork tool.
type coworkCall struct {
	cowork    Cowork
	arguments json.RawMessage
}

func (a coworkCall) do(ctx context.Context, name string) (Answer, error) {
	switch name {
	case FindInCowork:
		return a.find(ctx)
	case ReadNode:
		return a.read(ctx)
	case CreatePage:
		return a.create(ctx, NodePage)
	case ScheduleMeeting:
		return a.create(ctx, NodeSchedule)
	case EditNode:
		return a.edit(ctx)
	case WriteMeetingNotes:
		return a.append(ctx, NodeSchedule)
	case PostInRoom:
		return a.append(ctx, NodeChatRoom)
	case Recall:
		return a.recall(ctx)
	case ReadMemory:
		return a.readMemory(ctx)
	case Remember:
		return a.remember(ctx)
	case ReviseMemory:
		return a.revise(ctx)
	}
	return a.forget(ctx)
}

type findArguments struct {
	Query string `json:"query"`
	Under string `json:"under"`
}

func (a coworkCall) find(ctx context.Context) (Answer, error) {
	var args findArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	var (
		nodes []Node
		err   error
		title string
	)
	where := "the top"
	if args.Under != "" {
		where = args.Under
	}
	if args.Query != "" {
		nodes, err = a.cowork.Search(ctx, args.Under, args.Query)
		title = fmt.Sprintf("# Found %q under %s", args.Query, where)
	} else {
		nodes, err = a.cowork.Children(ctx, args.Under)
		title = "# In " + where
	}
	if err != nil {
		return Answer{}, err
	}
	return Answer{Text: nodeList(title, nodes)}, nil
}

// nodeList is nodes as a markdown list under title.
func nodeList(title string, nodes []Node) string {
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

// breaks makes every line break a model may read as one a space.
var breaks = strings.NewReplacer(
	"\r\n", " ", "\r", " ", "\n", " ", "\v", " ", "\f", " ", "\u0085", " ", "\u2028", " ", "\u2029", " ",
)

// oneLine is a name others wrote as it stands in a line of an answer,
// which no word of it leaves.
func oneLine(s string) string { return breaks.Replace(s) }

// linkLine is a node as a line of a list: a link to it, its type and
// its path.
func linkLine(n Node) string {
	return fmt.Sprintf("[%s](node:%s) · %s · %s", oneLine(n.Name), n.ID, n.Type, oneLine(n.Path))
}

type readNodeArguments struct {
	ID     string `json:"id"`
	Follow bool   `json:"follow"`
}

func (a coworkCall) read(ctx context.Context) (Answer, error) {
	var args readNodeArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	n, err := a.cowork.Node(ctx, args.ID)
	if err != nil {
		return Answer{}, err
	}
	var b strings.Builder
	whole := n
	whole.Body = a.questioned(ctx, n)
	b.WriteString(written(whole))
	var linked []Node
	links := references(n.Body, "node")
	for _, id := range links[:min(len(links), linksRead)] {
		// A link to what the bot does not reach is left out.
		if one, err := a.cowork.Node(ctx, id); err == nil {
			linked = append(linked, one)
		}
	}
	section(&b, "Links", linked, args.Follow)
	if more := len(links) - linksRead; more > 0 {
		fmt.Fprintf(&b, "\n(It links %d more, not listed: read one by the id its link holds.)\n", more)
	}
	back, err := a.cowork.Backlinks(ctx, n.ID)
	if err != nil {
		return Answer{}, err
	}
	var linking []Node
	for _, one := range back {
		if args.Follow && len(linking) < followed {
			if whole, err := a.cowork.Node(ctx, one.ID); err == nil {
				one = whole
			}
		}
		linking = append(linking, one)
	}
	section(&b, "Backlinks", linking, args.Follow)
	if n.Type == NodeDrawer {
		held, err := a.cowork.Children(ctx, n.Path)
		if err != nil {
			return Answer{}, err
		}
		section(&b, "Holds", held, false)
	}
	return Answer{Text: b.String()}, nil
}

// questioned is n's body as a bot reads it: quoted, with each question asked on the page after the line that
// draws it.
func (a coworkCall) questioned(ctx context.Context, n Node) string {
	if !tasktool.HasQuestions(n.Body) {
		return quotedBody(n.Body, nil)
	}
	questions, err := a.cowork.Questions(ctx, n.ID)
	if err != nil {
		return quotedBody(n.Body, nil) + "\n\n(The questions of this page could not be read now.)"
	}
	return quotedBody(n.Body, questions)
}

// quotedBody is a page's body as a bot reads it, empty for none.
func quotedBody(body string, questions []tasktool.Question) string {
	if body == "" {
		return ""
	}
	return tasktool.QuoteBody(body, questions)
}

// written is a node as markdown: what it is, its properties, a drawer's
// fields, and its body.
func written(n Node) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n- id: %s\n- type: %s\n- path: %s\n- version: %d\n- author: %s\n- editor: %s\n- changed: %s\n",
		oneLine(n.Name), n.ID, n.Type, oneLine(n.Path), n.Version, n.Author, n.Editor, n.ChangedAt.Format(time.RFC3339))
	for _, k := range slices.Sorted(maps.Keys(n.Properties)) {
		v, _ := json.Marshal(n.Properties[k])
		fmt.Fprintf(&b, "- %s: %s\n", oneLine(k), v)
	}
	if n.Drawer != nil {
		fields := make([]string, 0, len(n.Drawer.Fields))
		for _, f := range n.Drawer.Fields {
			field := f.Name + " (" + f.Kind
			if len(f.Options) > 0 {
				field += ": " + strings.Join(f.Options, ", ")
			}
			fields = append(fields, field+")")
		}
		fmt.Fprintf(&b, "- fields: %s\n- default type: %s\n", oneLine(strings.Join(fields, "; ")), n.Drawer.DefaultType)
	}
	if n.Body != "" {
		b.WriteString("\n" + n.Body + "\n")
	}
	return b.String()
}

// section adds a list of nodes under heading, with the first bodies
// where whole.
func section(b *strings.Builder, heading string, nodes []Node, whole bool) {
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
		fmt.Fprintf(b, "\n### %s\n\n%s\n", oneLine(n.Name), quotedBody(string(body), nil))
	}
}

type placedArguments struct {
	Parent     string         `json:"parent"`
	Name       string         `json:"name"`
	Body       *string        `json:"body"`
	Properties map[string]any `json:"properties"`
	// A meeting's fixed fields (ADR-0294).
	Start     *time.Time `json:"start"`
	End       *time.Time `json:"end"`
	Attendees []string   `json:"attendees"`
}

// done is what a write is answered: the node as the Cowork keeps it.
type done struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Type    string `json:"type"`
	Version int    `json:"version"`
}

func doneOf(n Node) done {
	return done{ID: n.ID, Path: n.Path, Type: n.Type, Version: n.Version}
}

func (a coworkCall) create(ctx context.Context, kind string) (Answer, error) {
	var args placedArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	d := NodeDraft{Parent: args.Parent, Name: args.Name, Type: kind, Body: args.Body, Properties: args.Properties}
	if kind == NodeSchedule {
		s, err := a.schedule(ctx, args)
		if err != nil {
			return Answer{}, err
		}
		d.Schedule = s
	}
	n, err := a.cowork.Create(ctx, d)
	if err != nil {
		return Answer{}, unsettled(err, "look for it with find_in_cowork")
	}
	return structured(doneOf(n))
}

// schedule answers a new meeting's fixed fields: the start given, else
// the time of day its properties hold, else none, for the store's
// default.
func (a coworkCall) schedule(ctx context.Context, args placedArguments) (*Schedule, error) {
	start := args.Start
	if start == nil {
		start = starts(args.Properties)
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
	return &Schedule{Start: *start, End: args.End, Attendees: attendees}, nil
}

// starts answers the earliest of properties that holds a time of day, nil for none: a date alone is none.
func starts(properties map[string]any) *time.Time {
	var first *time.Time
	take := func(v any) {
		s, _ := v.(string)
		if at, err := time.Parse(time.RFC3339, s); err == nil && (first == nil || at.Before(*first)) {
			first = &at
		}
	}
	for _, v := range properties {
		if list, ok := v.([]any); ok {
			for _, one := range list {
				take(one)
			}
			continue
		}
		take(v)
	}
	return first
}

// who answers how the Cowork names whom a call names: the bot itself
// for me.
func (a coworkCall) who(ctx context.Context, named string) (string, error) {
	if named == "me" {
		return a.cowork.Self(ctx)
	}
	return named, nil
}

type editArguments struct {
	ID         string         `json:"id"`
	Body       *string        `json:"body"`
	Version    int            `json:"version"`
	Properties map[string]any `json:"properties"`
}

// merged is cur with set's values, a null one removing its key.
func merged(cur map[string]any, set map[string]any) map[string]any {
	out := map[string]any{}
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

func (a coworkCall) edit(ctx context.Context) (Answer, error) {
	var args editArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	cur, err := a.cowork.Node(ctx, args.ID)
	if err != nil {
		return Answer{}, err
	}
	change := NodeChange{Body: args.Body, Version: args.Version}
	if args.Body != nil && change.Version == 0 {
		change.Version = cur.Version
	}
	if args.Properties != nil {
		change.Properties = merged(cur.Properties, args.Properties)
	}
	return a.change(ctx, cur, change)
}

// change writes c over cur and answers it.
func (a coworkCall) change(ctx context.Context, cur Node, c NodeChange) (Answer, error) {
	n, err := a.cowork.Change(ctx, cur.ID, c)
	if err != nil {
		return Answer{}, unsettled(err, "read it")
	}
	return structured(doneOf(n))
}

type appendArguments struct {
	ID    string `json:"id"`
	Notes string `json:"notes"`
	Text  string `json:"text"`
}

// append adds to the end of a meeting's or a chat room's body.
func (a coworkCall) append(ctx context.Context, kind string) (Answer, error) {
	var args appendArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	n, err := a.cowork.Node(ctx, args.ID)
	if err != nil {
		return Answer{}, err
	}
	if n.Type != kind {
		return Answer{}, fmt.Errorf("%q is a %s, not a %s", n.Name, n.Type, kind)
	}
	added := args.Notes
	if kind == NodeSchedule {
		if !strings.Contains(n.Body, "## Notes") {
			added = "## Notes\n\n" + added
		}
	} else {
		self, err := a.cowork.Self(ctx)
		if err != nil {
			return Answer{}, err
		}
		added = fmt.Sprintf("[@%s](person:%s): %s", a.cowork.Name(), self, args.Text)
	}
	body := strings.TrimRight(n.Body, "\n")
	if body != "" {
		body += "\n\n"
	}
	body += added + "\n"
	return a.change(ctx, n, NodeChange{Body: &body, Version: n.Version})
}

type recallArguments struct {
	Query  string `json:"query"`
	Parent string `json:"parent"`
}

func (a coworkCall) recall(ctx context.Context) (Answer, error) {
	var args recallArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	nodes, err := a.cowork.Memory(ctx, args.Parent, args.Query)
	if err != nil {
		return Answer{}, err
	}
	title := "# Your memory"
	if args.Query != "" {
		title = fmt.Sprintf("# %q in your memory", args.Query)
	}
	return Answer{Text: nodeList(title, nodes)}, nil
}

func (a coworkCall) readMemory(ctx context.Context) (Answer, error) {
	var args idArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	n, err := a.cowork.MemoryNode(ctx, args.ID)
	if err != nil {
		return Answer{}, err
	}
	return Answer{Text: written(n)}, nil
}

type rememberArguments struct {
	Parent string  `json:"parent"`
	Name   string  `json:"name"`
	Body   *string `json:"body"`
	Drawer bool    `json:"drawer"`
}

func (a coworkCall) remember(ctx context.Context) (Answer, error) {
	var args rememberArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	kind := NodePage
	if args.Drawer {
		kind = NodeDrawer
	}
	n, err := a.cowork.Remember(ctx, NodeDraft{Parent: args.Parent, Name: args.Name, Type: kind, Body: args.Body})
	if err != nil {
		return Answer{}, unsettled(err, "look with recall")
	}
	return structured(doneOf(n))
}

type reviseArguments struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

func (a coworkCall) revise(ctx context.Context) (Answer, error) {
	var args reviseArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	n, err := a.cowork.ChangeMemory(ctx, args.ID, NodeChange{Body: &args.Body})
	if err != nil {
		return Answer{}, unsettled(err, "look with recall")
	}
	return structured(doneOf(n))
}

func (a coworkCall) forget(ctx context.Context) (Answer, error) {
	var args idArguments
	if err := tasktool.Decode(a.arguments, &args); err != nil {
		return Answer{}, err
	}
	if err := a.cowork.Forget(ctx, args.ID); err != nil {
		return Answer{}, unsettled(err, "look with recall")
	}
	return structured(map[string]string{"forgotten": args.ID})
}
