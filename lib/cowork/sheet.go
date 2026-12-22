package cowork

import (
	"encoding/json"
	"slices"
	"unicode/utf8"
)

// The built-in properties every page has without a sheet defining
// them (ADR-0356 decision 2): what a page's header sets and the "my"
// lists and the wakes read, and what a task keeps beside them (ADR-0377).
const (
	PropertyTitle       PropertyID = "title"
	PropertyStatus      PropertyID = "status"
	PropertyAssignee    PropertyID = "assignee"
	PropertyAccountable PropertyID = "accountable"
	PropertyDue         PropertyID = "due"
	PropertyWhen        PropertyID = "when"
	PropertyAttendees   PropertyID = "attendees"
	PropertyRoom        PropertyID = "room"
	// PropertyNext is whoever a task in review waits on.
	PropertyNext PropertyID = "next"
	// PropertyRequestedBy is whoever first gave a task to someone.
	PropertyRequestedBy PropertyID = "requested_by"
	// PropertyOrigin names what a task was made from, as [ParseOrigin]
	// reads it. A task's moves alone write it, PropertyNext and
	// PropertyRequestedBy: its keeper refuses them in any other write.
	PropertyOrigin PropertyID = "origin"
)

// Builtins are the built-in properties, in the order a table shows
// them. The title is read from the page rather than its values, and a
// filter and a sort name it as they name the rest.
var Builtins = []Definition{
	{ID: PropertyTitle, Name: "title", Kind: KindText},
	{ID: PropertyStatus, Name: "status", Kind: KindStatus},
	{ID: PropertyAssignee, Name: "assignee", Kind: KindPerson},
	{ID: PropertyAccountable, Name: "accountable", Kind: KindPerson},
	{ID: PropertyDue, Name: "due", Kind: KindDate, Day: true},
	{ID: PropertyWhen, Name: "when", Kind: KindDate},
	{ID: PropertyAttendees, Name: "attendees", Kind: KindPeople},
	{ID: PropertyRoom, Name: "room", Kind: KindRelation},
	{ID: PropertyNext, Name: "next", Kind: KindPerson},
	{ID: PropertyRequestedBy, Name: "requested_by", Kind: KindPerson},
	{ID: PropertyOrigin, Name: "origin", Kind: KindText},
}

var builtinByID = func() map[PropertyID]Definition {
	m := map[PropertyID]Definition{}
	for _, d := range Builtins {
		m[d.ID] = d
	}
	return m
}()

// PageKind is what a page's body is. Any kind holds children,
// properties and views.
type PageKind string

// The kinds of page.
const (
	PageKindPage     PageKind = "page"
	PageKindCanvas   PageKind = "canvas"
	PageKindFile     PageKind = "file"
	PageKindChatRoom PageKind = "chat_room"
)

// PageKinds are the kinds a page may be.
var PageKinds = []PageKind{PageKindPage, PageKindCanvas, PageKindFile, PageKindChatRoom}

// Check refuses a kind of page that is none of [PageKinds].
func (k PageKind) Check() error {
	if !slices.Contains(PageKinds, k) {
		return ErrPageKind
	}
	return nil
}

// CheckTitle refuses a title longer than MaxTitleRunes or on more than
// one line. A title may be empty, and need not be unique among its
// siblings.
func CheckTitle(s string) error {
	if utf8.RuneCountInString(s) > MaxTitleRunes || !line(s) {
		return ErrTitle
	}
	return nil
}

// Sheet is what a page says of its children: the properties they have
// beside the built-in ones, how it shows them, and the body a new
// child starts with.
type Sheet struct {
	Properties []Definition `json:"properties"`
	Views      []View       `json:"views"`
	Template   string       `json:"template,omitempty"`
}

// NewSheet is the sheet of a page nobody has given one: no properties
// of its own, and a table, a board by status and a calendar by when.
func NewSheet() Sheet {
	return Sheet{
		Properties: []Definition{},
		Views: []View{
			{ID: "table", Name: "table", Layout: LayoutTable},
			{ID: "board", Name: "board", Layout: LayoutBoard, GroupBy: PropertyStatus},
			{ID: "calendar", Name: "calendar", Layout: LayoutCalendar, DateBy: PropertyWhen},
		},
	}
}

// Definitions are what the children of a page with sheet s have: the
// built-in properties and the ones s defines. A nil s is the top's,
// whose pages have the built-in ones alone.
func Definitions(s *Sheet) Defined {
	out := Defined{}
	for _, d := range Builtins {
		out[d.ID] = d
	}
	if s != nil {
		for _, d := range s.Properties {
			out[d.ID] = d
		}
	}
	return out
}

// Defined are the properties a page has, by ID.
type Defined map[PropertyID]Definition

// Check refuses a sheet that holds a definition or a view it may not,
// or, where it replaces old, changes the kind of a property old
// defines.
func (s Sheet) Check(old *Sheet) error {
	if len(s.Properties) > MaxProperties || len(s.Views) > MaxViews || len(s.Template) > MaxTemplateBytes || !text(s.Template) {
		return ErrSheet
	}
	seen := map[PropertyID]bool{}
	for _, d := range s.Properties {
		if seen[d.ID] {
			return ErrSheet
		}
		seen[d.ID] = true
		if err := d.check(); err != nil {
			return err
		}
	}
	if old != nil {
		for _, was := range old.Properties {
			i := slices.IndexFunc(s.Properties, func(d Definition) bool { return d.ID == was.ID })
			if i >= 0 && s.Properties[i].Kind != was.Kind {
				return ErrKindChanged
			}
		}
	}
	defs := Definitions(&s)
	views := map[string]bool{}
	for _, v := range s.Views {
		if views[v.ID] {
			return ErrView
		}
		views[v.ID] = true
		if err := v.Check(defs); err != nil {
			return err
		}
	}
	return nil
}

// Patch applies a write of some values over cur: each names a property
// the page has and holds what its kind holds, and null takes a value
// away. The title is not a value and is refused here. cur is not
// changed.
func (d Defined) Patch(cur Values, patch map[PropertyID]json.RawMessage) (Values, error) {
	out := Values{}
	for id, v := range cur {
		out[id] = v
	}
	for id, raw := range patch {
		def, ok := d[id]
		if !ok || id == PropertyTitle {
			return nil, ErrProperty
		}
		if isNull(raw) {
			delete(out, id)
			continue
		}
		v, ok := def.Parse(raw)
		if !ok {
			return nil, ErrProperty
		}
		out[id] = v
	}
	return out, nil
}

// Fit keeps the values d defines with the kind they hold and drops the
// rest, for a page moved under another parent or whose parent's sheet
// changed. A select's value whose option is gone is dropped too, and
// a time where the date is a day.
func (d Defined) Fit(v Values) Values {
	out := Values{}
	for id, value := range v {
		def, ok := d[id]
		if !ok || def.Kind != value.kind || def.Kind == KindSelect && def.option(value.str) < 0 || def.Day && !value.date.Day {
			continue
		}
		out[id] = value
	}
	return out
}
