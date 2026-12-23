package disk

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/cowork"
)

// The node API the rest of the app still speaks projects a page onto a
// node and back. A page keeps its values by property ID, its children's
// properties in a sheet and a to-do's or schedule's fields as built-in
// values; a node names its properties by field name. The conversions
// below are the one place the two meet, and neither loses what the other
// holds: what a node cannot say stays on the page.

// Keys of a page's Extra the projection reads and writes.
const (
	extraView        = "drawer.view"
	extraDefaultType = "drawer.defaultType"
	extraTemplate    = "drawer.template"
)

// dateJSON is a date value in the form ADR-0363 decision 4 gives it.
type dateJSON struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
}

// fieldKind is the kind of property a drawer field of kind k becomes.
func propertyKind(k document.FieldKind) cowork.Kind {
	switch k {
	case document.FieldNumber:
		return cowork.KindNumber
	case document.FieldDate:
		return cowork.KindDate
	case document.FieldPerson:
		return cowork.KindPerson
	case document.FieldSelect:
		return cowork.KindSelect
	case document.FieldCheckbox:
		return cowork.KindCheckbox
	}
	return cowork.KindText
}

// fieldKindOf is the drawer field kind of a property kind.
func fieldKindOf(k cowork.Kind) document.FieldKind {
	switch k {
	case cowork.KindNumber:
		return document.FieldNumber
	case cowork.KindDate:
		return document.FieldDate
	case cowork.KindPerson:
		return document.FieldPerson
	case cowork.KindSelect:
		return document.FieldSelect
	case cowork.KindCheckbox:
		return document.FieldCheckbox
	}
	return document.FieldText
}

// layoutOf is the layout of the view a drawer shows its children in.
func layoutOf(v document.View) cowork.Layout {
	switch v {
	case document.ViewBoard:
		return cowork.LayoutBoard
	case document.ViewCalendar:
		return cowork.LayoutCalendar
	}
	return cowork.LayoutTable
}

// newSheet is the sheet of a drawer d: a property for each field, the
// views of a new sheet with the one d shows first, and its template.
// Where old is the sheet the page had, a field its projection already
// named keeps its definition, whatever kind the node form could not say,
// an option that keeps its name keeps its ID, and the views stay, but
// for one that no longer fits the properties.
func newSheet(d document.Drawer, old *cowork.Sheet) cowork.Sheet {
	sheet := cowork.NewSheet()
	sheet.Properties = make([]cowork.Definition, 0, len(d.Fields))
	for _, f := range d.Fields {
		def := cowork.Definition{ID: cowork.PropertyID(cowork.NewID()), Name: f.Name, Kind: propertyKind(f.Kind)}
		var was cowork.Definition
		if old != nil {
			if i := slices.IndexFunc(old.Properties, func(o cowork.Definition) bool { return o.Name == f.Name && fieldKindOf(o.Kind) == f.Kind }); i >= 0 {
				was = old.Properties[i]
				def = was
				def.Options = nil
			}
		}
		if f.Kind != document.FieldSelect {
			def.Options = was.Options
		}
		for _, o := range f.Options {
			opt := cowork.Option{ID: cowork.NewID(), Name: o, Color: cowork.ColorGray}
			if i := slices.IndexFunc(was.Options, func(w cowork.Option) bool { return w.Name == o }); i >= 0 {
				opt = was.Options[i]
			}
			def.Options = append(def.Options, opt)
		}
		sheet.Properties = append(sheet.Properties, def)
	}
	if old != nil {
		defs := cowork.Definitions(&sheet)
		sheet.Views = slices.DeleteFunc(slices.Clone(old.Views), func(v cowork.View) bool { return v.Check(defs) != nil })
	}
	// The view a drawer shows leads, where the drawer says another one.
	want := layoutOf(d.View)
	slices.SortStableFunc(sheet.Views, func(a, b cowork.View) int {
		switch {
		case a.Layout == want && b.Layout != want:
			return -1
		case b.Layout == want && a.Layout != want:
			return 1
		}
		return 0
	})
	if len(d.Template) <= cowork.MaxTemplateBytes {
		sheet.Template = d.Template
	}
	// A node's drawer says nothing of the page's drawer mark or of its
	// own properties.
	return sheet.Keep(old)
}

// ownAlone is the sheet of a page that stops being a drawer: what it
// keeps to itself stays, and nil where that is nothing.
func ownAlone(old *cowork.Sheet) *cowork.Sheet {
	if old == nil || len(old.Own) == 0 {
		return nil
	}
	sheet := cowork.NewSheet()
	sheet.Own = old.Own
	return &sheet
}

// same says whether two parts of a node are written the same.
func same(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

// valuesAfter is the values page p holds once node n, which was was, is
// written: the page's own, with what n says differently. A page moved
// under another parent has that parent's properties and its own beside
// the built-in ones, and one trashing keeps what it had.
func (s *Store) valuesAfter(p page.Page, was, n document.Node, moved, trashing bool) (map[cowork.PropertyID]json.RawMessage, error) {
	out := maps.Clone(p.Properties)
	if out == nil {
		out = map[cowork.PropertyID]json.RawMessage{}
	}
	parent := s.sheetOf(p.Parent)
	if moved {
		builtin := cowork.PageDefinitions(nil, p.Sheet)
		maps.DeleteFunc(out, func(id cowork.PropertyID, _ json.RawMessage) bool {
			_, ok := builtin[id]
			return !ok
		})
	}
	changed := document.Properties{}
	for name, v := range n.Properties {
		if before, ok := was.Properties[name]; moved || !ok || !same(before, v) {
			changed[name] = v
		}
	}
	set, err := valuesFor(changed, parent)
	if err != nil {
		return nil, err
	}
	if !moved && !trashing && parent != nil {
		for _, def := range parent.Properties {
			_, had := was.Properties[def.Name]
			if _, has := n.Properties[def.Name]; had && !has {
				delete(out, def.ID)
			}
		}
	}
	maps.Copy(out, set)

	before, after := map[cowork.PropertyID]json.RawMessage{}, map[cowork.PropertyID]json.RawMessage{}
	itemValues(before, was.Schedule, was.Todo)
	itemValues(after, n.Schedule, n.Todo)
	for id := range before {
		if _, ok := after[id]; !ok {
			delete(out, id)
		}
	}
	for id, v := range after {
		if !bytes.Equal(before[id], v) {
			out[id] = v
		}
	}
	return out, nil
}

// drawerExtra is what a drawer says that its sheet cannot: the view it
// is shown in (a list and a table are one layout), its default type and
// a template too long for a sheet.
func drawerExtra(extra map[string]json.RawMessage, d document.Drawer) map[string]json.RawMessage {
	if extra == nil {
		extra = map[string]json.RawMessage{}
	}
	put := func(key string, v any) {
		raw, _ := json.Marshal(v)
		extra[key] = raw
	}
	put(extraView, d.View)
	if d.DefaultType != document.NodePage {
		put(extraDefaultType, d.DefaultType)
	} else {
		delete(extra, extraDefaultType)
	}
	if len(d.Template) > cowork.MaxTemplateBytes {
		put(extraTemplate, d.Template)
	} else {
		delete(extra, extraTemplate)
	}
	return extra
}

// drawerOf is what the page says of its children, as a drawer.
func drawerOf(p page.Page) *document.Drawer {
	d := document.DefaultDrawer()
	if p.Sheet == nil {
		return &d
	}
	d.Fields = make([]document.Field, 0, len(p.Sheet.Properties))
	for _, def := range p.Sheet.Properties {
		f := document.Field{Name: def.Name, Kind: fieldKindOf(def.Kind)}
		// A node names a select's options alone.
		if f.Kind == document.FieldSelect {
			for _, o := range def.Options {
				f.Options = append(f.Options, o.Name)
			}
		}
		d.Fields = append(d.Fields, f)
	}
	d.Template = p.Sheet.Template
	if raw, ok := p.Extra[extraTemplate]; ok {
		_ = json.Unmarshal(raw, &d.Template)
	}
	if raw, ok := p.Extra[extraDefaultType]; ok {
		_ = json.Unmarshal(raw, &d.DefaultType)
	}
	if raw, ok := p.Extra[extraView]; ok {
		_ = json.Unmarshal(raw, &d.View)
	} else if len(p.Sheet.Views) > 0 {
		d.View = map[cowork.Layout]document.View{
			cowork.LayoutTable: document.ViewList, cowork.LayoutBoard: document.ViewBoard, cowork.LayoutCalendar: document.ViewCalendar,
		}[p.Sheet.Views[0].Layout]
	}
	return &d
}

// valuesOf is the properties of a page named by the field of its
// parent's sheet, in the form a node holds them: a date as its start, a
// select as its option's name.
func valuesOf(values map[cowork.PropertyID]json.RawMessage, parent *cowork.Sheet) document.Properties {
	out := document.Properties{}
	if parent == nil {
		return out
	}
	for _, def := range parent.Properties {
		raw, ok := values[def.ID]
		if !ok {
			continue
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			continue
		}
		switch def.Kind {
		case cowork.KindDate:
			var d dateJSON
			if json.Unmarshal(raw, &d) != nil {
				continue
			}
			v = d.Start
		case cowork.KindSelect:
			id, _ := v.(string)
			i := slices.IndexFunc(def.Options, func(o cowork.Option) bool { return o.ID == id })
			if i < 0 {
				continue
			}
			v = def.Options[i].Name
		}
		out[def.Name] = v
	}
	return out
}

// valuesFor is the values a node's properties hold by property ID, each
// checked as its kind holds it. A name the parent's sheet does not
// define, or a value its kind refuses, is ErrProperty.
func valuesFor(p document.Properties, parent *cowork.Sheet) (map[cowork.PropertyID]json.RawMessage, error) {
	out := map[cowork.PropertyID]json.RawMessage{}
	for name, v := range p {
		var def cowork.Definition
		if parent != nil {
			if i := slices.IndexFunc(parent.Properties, func(d cowork.Definition) bool { return d.Name == name }); i >= 0 {
				def = parent.Properties[i]
			}
		}
		if def.ID == "" {
			return nil, document.ErrProperty
		}
		switch def.Kind {
		case cowork.KindDate:
			s, _ := v.(string)
			v = dateJSON{Start: s}
		case cowork.KindSelect:
			s, _ := v.(string)
			i := slices.IndexFunc(def.Options, func(o cowork.Option) bool { return o.Name == s })
			if i < 0 {
				return nil, document.ErrProperty
			}
			v = def.Options[i].ID
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, document.ErrProperty
		}
		if _, ok := def.Parse(raw); !ok {
			return nil, document.ErrProperty
		}
		out[def.ID] = raw
	}
	return out, nil
}

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// itemValues puts a schedule's or a to-do's fields on values as the
// built-in properties of ADR-0356 decision 2.
func itemValues(values map[cowork.PropertyID]json.RawMessage, sc *document.Schedule, td *document.Todo) {
	if sc != nil {
		d := dateJSON{Start: sc.Start.UTC().Format(time.RFC3339Nano)}
		if sc.End != nil {
			d.End = sc.End.UTC().Format(time.RFC3339Nano)
		}
		values[cowork.PropertyWhen] = raw(d)
		values[cowork.PropertyAttendees] = raw(append([]string{}, sc.Attendees...))
		if sc.Room != "" {
			values[cowork.PropertyRoom] = raw(sc.Room)
		}
	}
	if td != nil {
		values[cowork.PropertyStatus] = raw(string(td.Status))
		values[cowork.PropertyAccountable] = raw(td.Accountable)
		if td.Assignee != "" {
			values[cowork.PropertyAssignee] = raw(td.Assignee)
		}
		if td.Due != "" {
			values[cowork.PropertyDue] = raw(dateJSON{Start: td.Due})
		}
	}
}

// itemsOf is the schedule and the to-do a page's built-in values make.
func itemsOf(p page.Page) (*document.Schedule, *document.Todo) {
	var sc *document.Schedule
	var td *document.Todo
	str := func(id cowork.PropertyID) string {
		var s string
		_ = json.Unmarshal(p.Properties[id], &s)
		return s
	}
	if r, ok := p.Properties[cowork.PropertyWhen]; ok {
		var d dateJSON
		_ = json.Unmarshal(r, &d)
		sc = &document.Schedule{Attendees: []string{}, Room: str(cowork.PropertyRoom)}
		sc.Start, _ = time.Parse(time.RFC3339, d.Start)
		sc.Start = sc.Start.UTC()
		if d.End != "" {
			end, _ := time.Parse(time.RFC3339, d.End)
			end = end.UTC()
			sc.End = &end
		}
		_ = json.Unmarshal(p.Properties[cowork.PropertyAttendees], &sc.Attendees)
		if sc.Attendees == nil {
			sc.Attendees = []string{}
		}
	}
	if _, ok := p.Properties[cowork.PropertyStatus]; ok || p.Properties[cowork.PropertyAccountable] != nil {
		td = &document.Todo{
			Assignee: str(cowork.PropertyAssignee), Accountable: str(cowork.PropertyAccountable),
			Status: document.TodoStatus(str(cowork.PropertyStatus)), Runs: []document.TodoRun{},
		}
		var d dateJSON
		_ = json.Unmarshal(p.Properties[cowork.PropertyDue], &d)
		td.Due = d.Start
		for _, r := range p.Runs {
			td.Runs = append(td.Runs, document.TodoRun{Bot: r.Bot, At: r.At, Outcome: document.RunOutcome(r.Outcome), Note: r.Note})
		}
	}
	return sc, td
}

// kindOf is the kind of page a node of type t is.
func kindOf(t document.NodeType) cowork.PageKind {
	switch t {
	case document.NodeChatRoom:
		return cowork.PageKindChatRoom
	case document.NodeFile:
		return cowork.PageKindFile
	case document.NodeCanvas:
		return cowork.PageKindCanvas
	}
	return cowork.PageKindPage
}

// ownOnly says whether a sheet holds nothing but the page's own
// properties, which say nothing of pages under it.
func ownOnly(s *cowork.Sheet) bool {
	views := len(s.Views) == 0 || same(s.Views, cowork.NewSheet().Views)
	return s.Own != nil && len(s.Properties) == 0 && views && s.Template == "" && !s.Marked()
}

// typeOf is the type of node a page projects as: a page that has a
// sheet of more than its own properties is a drawer, one with a time a schedule and one with a status or
// someone accountable a to-do.
func typeOf(p page.Page) document.NodeType {
	switch p.Kind {
	case cowork.PageKindChatRoom:
		return document.NodeChatRoom
	case cowork.PageKindFile:
		return document.NodeFile
	case cowork.PageKindCanvas:
		return document.NodeCanvas
	}
	switch {
	case p.Sheet != nil && !ownOnly(p.Sheet):
		return document.NodeDrawer
	case p.Properties[cowork.PropertyWhen] != nil:
		return document.NodeSchedule
	case p.Properties[cowork.PropertyStatus] != nil || p.Properties[cowork.PropertyAccountable] != nil:
		return document.NodeTodo
	}
	return document.NodePage
}
