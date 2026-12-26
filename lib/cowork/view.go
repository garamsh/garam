package cowork

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// Layout is how a view shows a page's children.
type Layout string

// The layouts of a view.
const (
	LayoutTable    Layout = "table"
	LayoutBoard    Layout = "board"
	LayoutCalendar Layout = "calendar"
	LayoutList     Layout = "list"
)

// Layouts are the layouts a view may have.
var Layouts = []Layout{LayoutTable, LayoutBoard, LayoutCalendar, LayoutList}

// Direction is the way a sort key orders.
type Direction string

// The directions of a sort key.
const (
	Ascending  Direction = "ascending"
	Descending Direction = "descending"
)

// SortKey is one property a sort orders by.
type SortKey struct {
	Property  PropertyID `json:"property"`
	Direction Direction  `json:"direction"`
}

// The facts of a page a query may sort by beside its properties
// (ADR-0388). No property's ID holds a dot. A filter, a write and a
// sheet's view that name one are refused.
const (
	SortChanged PropertyID = ".changed"
	SortSize    PropertyID = ".size"
	SortType    PropertyID = ".type"
)

// facts are the sort names as definitions, which order as their kinds
// do. They are in no [Defined], so nothing else reads them.
var facts = Defined{
	SortChanged: {ID: SortChanged, Kind: KindDate},
	SortSize:    {ID: SortSize, Kind: KindNumber},
	SortType:    {ID: SortType, Kind: KindText},
}

// Query is a filter, every condition of which a child passes, and a
// sort, after whose keys children order by position and then by ID.
type Query struct {
	Filter []Condition `json:"filter"`
	Sort   []SortKey   `json:"sort"`
}

// View is one way a page shows its children, kept on its sheet.
type View struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Layout Layout `json:"layout"`
	Query
	// GroupBy is the status or select property a board's columns are.
	GroupBy PropertyID `json:"groupBy,omitempty"`
	// DateBy is the date property a calendar places a child by.
	DateBy PropertyID `json:"dateBy,omitempty"`
	// Hidden are the properties the view does not show.
	Hidden []PropertyID `json:"hidden,omitempty"`
}

// Check refuses a view whose layout, query, grouping or placing does
// not fit the properties a page's children have.
func (v View) Check(defs Defined) error {
	if !idPattern.MatchString(v.ID) || !name(v.Name) || !slices.Contains(Layouts, v.Layout) {
		return ErrView
	}
	if _, err := v.Query.Compile(defs, Context{}); err != nil {
		return err
	}
	for _, k := range v.Sort {
		if _, ok := facts[k.Property]; ok {
			return ErrView
		}
	}
	group, place := defs[v.GroupBy], defs[v.DateBy]
	switch {
	case (v.Layout == LayoutBoard) != (v.GroupBy != ""),
		v.GroupBy != "" && group.Kind != KindStatus && group.Kind != KindSelect,
		(v.Layout == LayoutCalendar) != (v.DateBy != ""),
		v.DateBy != "" && place.Kind != KindDate:
		return ErrView
	}
	for _, id := range v.Hidden {
		if _, ok := defs[id]; !ok {
			return ErrView
		}
	}
	return nil
}

// Row is one child of a page as a view reads it.
type Row struct {
	ID       string
	Title    string
	Position string
	Values   Values
	// Changed is when the page last changed, Size how many bytes its
	// content is, and Type a file's checked media type or else the
	// page's kind. Only a sort reads them.
	Changed time.Time
	Size    int64
	Type    string
}

// value is the row's value for a property, its title for the title and
// its fact for a sort name.
func (r Row) value(d Definition) Value {
	switch d.ID {
	case PropertyTitle:
		return textOrNone(r.Title)
	case SortChanged:
		if r.Changed.IsZero() {
			return Value{}
		}
		// To the second, which is what a cursor writes: a finer time
		// would order a row differently once read back.
		return DateValue(Date{Start: r.Changed.UTC().Truncate(time.Second)})
	case SortSize:
		return Number(float64(r.Size))
	case SortType:
		return textOrNone(r.Type)
	}
	v := r.Values[d.ID]
	if v.kind != d.Kind {
		return Value{}
	}
	return v
}

func textOrNone(s string) Value {
	if s == "" {
		return Value{}
	}
	return Text(s)
}

// Compiled is a query read against the properties a page's children
// have, for whoever queries.
type Compiled struct {
	tests []test
	keys  []compiledKey
}

type compiledKey struct {
	def        Definition
	compare    func(Definition, Value, Value) int
	descending bool
}

// Compile reads a query, refusing a condition or a sort key the
// children's properties do not allow.
func (q Query) Compile(defs Defined, ctx Context) (Compiled, error) {
	if len(q.Filter) > MaxConditions {
		return Compiled{}, ErrFilter
	}
	if len(q.Sort) > MaxSortKeys {
		return Compiled{}, ErrSort
	}
	var out Compiled
	for _, c := range q.Filter {
		t, err := c.compile(defs, ctx)
		if err != nil {
			return Compiled{}, err
		}
		out.tests = append(out.tests, t)
	}
	seen := map[PropertyID]bool{}
	for _, k := range q.Sort {
		def, ok := defs[k.Property]
		if fact, is := facts[k.Property]; is {
			def, ok = fact, true
		}
		compare := kinds[def.Kind].compare
		if !ok || compare == nil || seen[k.Property] || k.Direction != Ascending && k.Direction != Descending {
			return Compiled{}, ErrSort
		}
		seen[k.Property] = true
		out.keys = append(out.keys, compiledKey{def: def, compare: compare, descending: k.Direction == Descending})
	}
	return out, nil
}

// Apply keeps the rows every condition passes, ordered by the sort. A
// row without a value for a key comes after those with one, whichever
// the direction. rows is not changed.
func (c Compiled) Apply(rows []Row) []Row {
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		if c.passes(r) {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, c.compare)
	return out
}

func (c Compiled) passes(r Row) bool {
	for _, t := range c.tests {
		if !t(r) {
			return false
		}
	}
	return true
}

func (c Compiled) compare(a, b Row) int {
	for _, k := range c.keys {
		if n := k.order(a.value(k.def), b.value(k.def)); n != 0 {
			return n
		}
	}
	return cmp.Or(strings.Compare(a.Position, b.Position), strings.Compare(a.ID, b.ID))
}

func (k compiledKey) order(a, b Value) int {
	switch {
	case a.Empty() && b.Empty():
		return 0
	case a.Empty():
		return 1
	case b.Empty():
		return -1
	}
	n := k.compare(k.def, a, b)
	if k.descending {
		return -n
	}
	return n
}

// cursor is where a page of rows ended: the last row's sort values,
// position and ID, so the next page starts after it even where it has
// since changed or gone.
type cursor struct {
	Values   []json.RawMessage `json:"v"`
	Position string            `json:"p"`
	ID       string            `json:"i"`
}

// Page answers at most limit of rows, which Apply ordered, starting
// after the row the cursor after names, and the cursor of the next
// page, empty after the last. An empty after starts at the first.
func (c Compiled) Page(rows []Row, after string, limit int) ([]Row, string, error) {
	start := 0
	if after != "" {
		at, err := c.read(after)
		if err != nil {
			return nil, "", err
		}
		start, _ = slices.BinarySearchFunc(rows, at, func(r, at Row) int {
			if c.compare(r, at) <= 0 {
				return -1
			}
			return 1
		})
	}
	end := min(start+limit, len(rows))
	page := rows[start:end]
	if end == len(rows) || len(page) == 0 {
		return page, "", nil
	}
	return page, c.write(page[len(page)-1]), nil
}

func (c Compiled) write(r Row) string {
	cur := cursor{Position: r.Position, ID: r.ID}
	for _, k := range c.keys {
		raw, _ := json.Marshal(r.value(k.def))
		cur.Values = append(cur.Values, raw)
	}
	b, _ := json.Marshal(cur)
	return base64.RawURLEncoding.EncodeToString(b)
}

// read turns a cursor back into a row that orders where the one it
// was written from did.
func (c Compiled) read(s string) (Row, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Row{}, ErrCursor
	}
	var cur cursor
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cur); err != nil || len(cur.Values) != len(c.keys) {
		return Row{}, ErrCursor
	}
	r := Row{ID: cur.ID, Position: cur.Position, Values: Values{}}
	for i, k := range c.keys {
		if isNull(cur.Values[i]) {
			continue
		}
		v, ok := k.def.Parse(cur.Values[i])
		if !ok {
			return Row{}, ErrCursor
		}
		switch k.def.ID {
		case PropertyTitle:
			r.Title = v.str
		case SortChanged:
			r.Changed = v.date.Start
		case SortSize:
			r.Size = int64(v.num)
		case SortType:
			r.Type = v.str
		default:
			r.Values[k.def.ID] = v
		}
	}
	return r, nil
}

// Group is one column of a board: the status or option its rows hold,
// empty for the rows holding none.
type Group struct {
	Key  string
	Rows []Row
}

// GroupBy splits rows, in their order, by a status or select property:
// a group for each status or option in its order, every one present
// even where empty, then the rows holding none.
func GroupBy(def Definition, rows []Row) []Group {
	var keys []string
	switch def.Kind {
	case KindStatus:
		for _, s := range Statuses {
			keys = append(keys, string(s))
		}
	case KindSelect:
		for _, o := range def.Options {
			keys = append(keys, o.ID)
		}
	}
	groups := make([]Group, len(keys)+1)
	for i, k := range keys {
		groups[i].Key = k
	}
	for _, r := range rows {
		i := slices.Index(keys, r.value(def).str)
		if i < 0 {
			i = len(keys)
		}
		groups[i].Rows = append(groups[i].Rows, r)
	}
	return groups
}

// Within keeps the rows, in their order, whose date for a date
// property shares time with the span from from to to, read in loc: the
// days and times a calendar shows.
func Within(def Definition, rows []Row, from, to time.Time, loc *time.Location) []Row {
	if loc == nil {
		loc = time.UTC
	}
	var out []Row
	for _, r := range rows {
		v := r.value(def)
		if v.Empty() {
			continue
		}
		start, end := v.date.span(loc)
		if meets(start, end, from, to) {
			out = append(out, r)
		}
	}
	return out
}
