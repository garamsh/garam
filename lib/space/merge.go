package space

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// The refusals of a merge.
var (
	ErrContent = errorx.NewWithCode(errorx.KindInvalidArgument, "space.content",
		"the content of an item is a JSON object", nil)
	ErrNewer = errorx.NewWithCode(errorx.KindFailedPrecondition, "space.newer",
		"a newer version of garam wrote this item", nil)
)

// Clash is one place two devices changed in two ways. Mine and Theirs
// are its value as this device and garam have it, nil where one took it
// away.
type Clash struct {
	// Path is the field, and below it what of the field: "title",
	// "body/2", "properties/p-1".
	Path   string          `json:"path"`
	Mine   json.RawMessage `json:"mine,omitempty"`
	Theirs json.RawMessage `json:"theirs,omitempty"`
}

// Choice is the owner's answer to a clash. It holds for the clash as
// they saw it: where either side changed since, it is asked again.
type Choice struct {
	Clash
	TakeMine bool `json:"takeMine"`
}

// Merged is two changes of one item put together. While it has clashes
// Content holds garam's at each, and is not written: the device keeps
// its own until the owner has chosen.
type Merged struct {
	Content json.RawMessage `json:"content"`
	Clashes []Clash         `json:"clashes,omitempty"`
	// Refused are the moves on a task that can no longer be made over
	// what garam has, which the owner is told of with their words.
	Refused []Refusal `json:"refused,omitempty"`
	// Untrashed says that the page stays out of the trash because it was
	// changed on the other device.
	Untrashed bool `json:"untrashed,omitempty"`
}

// Merge puts mine and theirs, two changes of base, together. base is nil
// where the two have no content in common, and every difference is then
// asked. mine is this device's and theirs garam's.
func Merge(kind Kind, base, mine, theirs json.RawMessage, choices ...Choice) (Merged, error) {
	m := merging{choices: choices}
	b, err := object(base)
	if err != nil && base != nil {
		return Merged{}, err
	}
	o, err := object(mine)
	if err != nil {
		return Merged{}, err
	}
	t, err := object(theirs)
	if err != nil {
		return Merged{}, err
	}
	for _, side := range []map[string]any{o, t} {
		if format(side) > Format {
			return Merged{}, ErrNewer
		}
		if kind == KindTask && !allNamed(list(side["moves"]), list(side["questions"])) {
			return Merged{}, ErrContent
		}
	}

	var out map[string]any
	switch kind {
	case KindTask:
		out = m.task(b, o, t)
	case KindPage:
		out = m.fields("", b, o, t, nil)
		m.trash(b, o, t, out)
	case KindSkill:
		out = m.skill(b, o, t)
	default:
		out = m.fields("", b, o, t, nil)
	}
	if outside := union(list(b["outside"]), list(t["outside"]), list(o["outside"])); len(outside) > 0 {
		out["outside"] = outside
	}
	content, err := encode(out)
	if err != nil {
		return Merged{}, err
	}
	return Merged{Content: content, Clashes: m.clashes, Refused: m.refused, Untrashed: m.untrashed}, nil
}

type merging struct {
	choices   []Choice
	clashes   []Clash
	refused   []Refusal
	untrashed bool
}

// whole are the fields that mean something only together: each is one
// device's or the other's. Those with a * are every field of the object.
var whole = []string{"place", "file", "due", "words", "copied", "properties/*", "questions/*/question"}

// quiet are the fields no one is asked about, and whose they are where
// both changed them: garam's, or this device's, which writes the merge.
var quiet = map[string]bool{
	"place": false, "reference": false, "questions/*/answer": false, "later/*": false, "notices/*": false,
	"trashedAt": false, "closedAt": false, "createdAt": false,
	"changedAt": true, "editedAt": true, "editor": true,
}

// pattern is path with the name of each thing in a list or a map as *.
func pattern(path string) string {
	parts := strings.Split(path, "/")
	for i := 1; i < len(parts); i += 2 {
		parts[i] = "*"
	}
	return strings.Join(parts, "/")
}

// value merges one value, nil where a side has none. Where one side took
// away what the other changed, the change stays.
func (m *merging) value(path string, base, mine, theirs any) any {
	switch {
	case reflect.DeepEqual(mine, theirs), reflect.DeepEqual(mine, base):
		return theirs
	case reflect.DeepEqual(theirs, base):
		return mine
	}
	p := pattern(path)
	if takeMine, ok := quiet[p]; ok {
		if takeMine {
			return either(mine, theirs)
		}
		return either(theirs, mine)
	}
	if mine == nil || theirs == nil {
		if base != nil {
			return either(mine, theirs)
		}
		return m.ask(path, mine, theirs)
	}
	if isText(base, mine, theirs) && (path == "body" || path == "text") {
		return m.body(path, text(base), text(mine), text(theirs))
	}
	if slices.Contains(whole, p) {
		if b, o, t, ok := lists(base, mine, theirs); ok && allStrings(b, o, t) {
			return m.set(b, o, t)
		}
		return m.ask(path, mine, theirs)
	}
	if o, ok := mine.(map[string]any); ok {
		if t, ok := theirs.(map[string]any); ok {
			b, _ := base.(map[string]any)
			return m.fields(path, b, o, t, nil)
		}
	}
	if b, o, t, ok := lists(base, mine, theirs); ok {
		switch {
		case allStrings(b, o, t):
			return m.set(b, o, t)
		case allNamed(b, o, t):
			return m.named(path, b, o, t)
		}
	}
	return m.ask(path, mine, theirs)
}

// fields merges two objects field by field, but for those in without.
func (m *merging) fields(path string, base, mine, theirs map[string]any, without []string) map[string]any {
	names := map[string]bool{}
	for _, side := range []map[string]any{mine, theirs} {
		for name := range side {
			names[name] = true
		}
	}
	out := map[string]any{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if slices.Contains(without, name) {
			continue
		}
		at := name
		if path != "" {
			at = path + "/" + name
		}
		if v := m.value(at, base[name], mine[name], theirs[name]); v != nil {
			out[name] = v
		}
	}
	return out
}

// ask is the value the owner chose, and garam's and a clash where they
// have not.
func (m *merging) ask(path string, mine, theirs any) any {
	if m.takesMine(Clash{Path: path, Mine: raw(mine), Theirs: raw(theirs)}) {
		return mine
	}
	return theirs
}

// takesMine says whether the owner chose this device's at c, which is
// left as a clash where they chose neither.
func (m *merging) takesMine(c Clash) bool {
	for _, choice := range m.choices {
		if choice.Path == c.Path && sameJSON(choice.Mine, c.Mine) && sameJSON(choice.Theirs, c.Theirs) {
			return choice.TakeMine
		}
	}
	m.clashes = append(m.clashes, c)
	return false
}

// set merges two lists of words that each stand once: garam's order,
// with what this device added after it.
func (m *merging) set(base, mine, theirs []any) any {
	out := []any{}
	for _, v := range theirs {
		if slices.Contains(mine, v) || !slices.Contains(base, v) {
			out = append(out, v)
		}
	}
	for _, v := range mine {
		if !slices.Contains(out, v) && !slices.Contains(base, v) {
			out = append(out, v)
		}
	}
	return out
}

// named merges two lists of objects that each have an ID.
func (m *merging) named(path string, base, mine, theirs []any) any {
	entries := func(side []any) []entry {
		out := make([]entry, 0, len(side))
		for _, v := range side {
			out = append(out, entry{v.(map[string]any)["id"].(string), v})
		}
		return out
	}
	out := []any{}
	for _, e := range ordered(entries(base), entries(mine), entries(theirs), func(id string, b, o, t any) any {
		return m.value(path+"/"+id, b, o, t)
	}) {
		out = append(out, e.value)
	}
	return out
}

// entry is one thing of a list, by its name.
type entry struct {
	name  string
	value any
}

// ordered merges two lists by the names of what they hold. merge answers
// what one name holds from the three values, each nil where a list has
// none, and nil where it goes. The order is the one a side changed, and
// garam's where both did; what only the other side added goes after what
// it stands after there.
func ordered(base, mine, theirs []entry, merge func(name string, base, mine, theirs any) any) []entry {
	lead, other := theirs, mine
	if !sameOrder(base, mine) && sameOrder(base, theirs) {
		lead, other = mine, theirs
	}
	out := []entry{}
	for _, e := range lead {
		if v := merge(e.name, find(base, e.name), find(mine, e.name), find(theirs, e.name)); v != nil {
			out = append(out, entry{e.name, v})
		}
	}
	for i, e := range other {
		if find(lead, e.name) != nil {
			continue
		}
		v := merge(e.name, find(base, e.name), find(mine, e.name), find(theirs, e.name))
		if v == nil {
			continue
		}
		at := 0
		for before := i - 1; before >= 0; before-- {
			if j := slices.IndexFunc(out, func(o entry) bool { return o.name == other[before].name }); j >= 0 {
				at = j + 1
				break
			}
		}
		// What both added at one place stands garam's first.
		for at < len(out) && find(base, out[at].name) == nil && find(other, out[at].name) == nil {
			at++
		}
		out = slices.Insert(out, at, entry{e.name, v})
	}
	return out
}

func find(entries []entry, name string) any {
	if i := slices.IndexFunc(entries, func(e entry) bool { return e.name == name }); i >= 0 {
		return entries[i].value
	}
	return nil
}

// sameOrder says whether side has what it kept of base in base's order.
func sameOrder(base, side []entry) bool {
	last := -1
	for _, e := range base {
		i := slices.IndexFunc(side, func(s entry) bool { return s.name == e.name })
		if i < 0 {
			continue
		}
		if i < last {
			return false
		}
		last = i
	}
	return true
}

// copied are the fields of a skill that is not its owner's own words.
// They come from one version of one source and stay together.
var copied = []string{"kind", "name", "summary", "body", "source"}

// skill merges a skill. One that was copied from somewhere is this
// device's copy or garam's, never words of both.
func (m *merging) skill(base, mine, theirs map[string]any) map[string]any {
	if mine["source"] == nil && theirs["source"] == nil {
		return m.fields("", base, mine, theirs, nil)
	}
	words := func(side map[string]any) any {
		out := map[string]any{}
		for _, name := range copied {
			if v := side[name]; v != nil {
				out[name] = v
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	out := m.fields("", base, mine, theirs, copied)
	taken, _ := m.value("copied", words(base), words(mine), words(theirs)).(map[string]any)
	maps.Copy(out, taken)
	return out
}

// trash keeps a page out of the trash that one device put there while
// the other changed more of it than its place.
func (m *merging) trash(base, mine, theirs, out map[string]any) {
	if base == nil || base["trashedAt"] != nil || out["trashedAt"] == nil ||
		mine["trashedAt"] != nil && theirs["trashedAt"] != nil {
		return
	}
	kept := theirs
	if mine["trashedAt"] == nil {
		kept = mine
	}
	about := []string{"place", "trashedAt", "editor", "changedAt", "outside"}
	for _, name := range slices.Concat(slices.Collect(maps.Keys(kept)), slices.Collect(maps.Keys(base))) {
		if !slices.Contains(about, name) && !reflect.DeepEqual(kept[name], base[name]) {
			delete(out, "trashedAt")
			m.untrashed = true
			return
		}
	}
}

func object(content json.RawMessage) (map[string]any, error) {
	d := json.NewDecoder(bytes.NewReader(content))
	d.UseNumber()
	var out map[string]any
	if err := d.Decode(&out); err != nil || out == nil {
		return nil, ErrContent
	}
	return out, nil
}

func format(content map[string]any) int64 {
	n, _ := content["format"].(json.Number)
	v, _ := n.Int64()
	return v
}

func encode(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, fmt.Errorf("encode content: %w", err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// raw is v as JSON, nil where it is none. v came out of JSON, so that it
// always goes back.
func raw(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := encode(v)
	return b
}

func sameJSON(a, b json.RawMessage) bool {
	read := func(r json.RawMessage) (v any) {
		if len(r) > 0 {
			_ = json.Unmarshal(r, &v)
		}
		return v
	}
	return reflect.DeepEqual(read(a), read(b))
}

func either(first, second any) any {
	if first != nil {
		return first
	}
	return second
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

func isText(base, mine, theirs any) bool {
	_, isMine := mine.(string)
	_, isTheirs := theirs.(string)
	_, isBase := base.(string)
	return isMine && isTheirs && (isBase || base == nil)
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func lists(base, mine, theirs any) (b, o, t []any, ok bool) {
	o, isMine := mine.([]any)
	t, isTheirs := theirs.([]any)
	return list(base), o, t, isMine && isTheirs
}

func allStrings(sides ...[]any) bool {
	return !slices.ContainsFunc(slices.Concat(sides...), func(v any) bool {
		_, ok := v.(string)
		return !ok
	})
}

func allNamed(sides ...[]any) bool {
	for _, side := range sides {
		names := map[string]bool{}
		for _, v := range side {
			o, _ := v.(map[string]any)
			name, _ := o["id"].(string)
			if name == "" || names[name] {
				return false
			}
			names[name] = true
		}
	}
	return true
}

func union(sides ...[]any) []any {
	var out []any
	for _, v := range slices.Concat(sides...) {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
