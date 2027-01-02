package cowork

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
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

// The facts of a page a query may sort by beside its properties
// (ADR-0388). No property's ID holds a dot. A filter, a write and a
// sheet's view that name one are refused.
const (
	SortChanged PropertyID = ".changed"
	SortSize    PropertyID = ".size"
	SortType    PropertyID = ".type"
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
// child starts with. It also holds the properties of the page itself
// that no parent gives it (ADR-0409).
type Sheet struct {
	Properties []Definition `json:"properties"`
	Views      []View       `json:"views"`
	Template   string       `json:"template,omitempty"`
	// Folder marks the page a folder (ADR-0388, ADR-0439). A write that
	// leaves the mark out says nothing of it: see [Sheet.Keep].
	Folder *bool `json:"folder,omitempty"`
	// Drawer is the mark under the name it had before ADR-0439, written
	// with the value of Folder so that a reader from before keeps it.
	//
	// Deprecated: read [Sheet.Marked] and write [Sheet.SetMark].
	Drawer *bool `json:"drawer,omitempty"`
	// AsTemplate marks the page a template (ADR-0436). It is said when the
	// page is made and no write after changes it: see [Sheet.Keep].
	AsTemplate bool `json:"asTemplate,omitempty"`
	// Own are the properties this page alone has, which its children
	// do not. A write that leaves them out keeps them and an empty list
	// takes them away: see [Sheet.Keep].
	Own []Definition `json:"ownProperties,omitzero"`
}

// UnmarshalJSON reads a sheet whose mark is under either name, folder
// before drawer, and holds it under both.
func (s *Sheet) UnmarshalJSON(b []byte) error {
	type plain Sheet
	var in plain
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*s = Sheet(in)
	s.SetMark(s.mark())
	return nil
}

// SetMark writes the folder mark, under both its names. A nil mark says
// nothing of it.
func (s *Sheet) SetMark(mark *bool) { s.Folder, s.Drawer = mark, mark }

func (s Sheet) mark() *bool {
	if s.Folder != nil {
		return s.Folder
	}
	return s.Drawer
}

// Mark is the folder mark of a request that may say it under its name,
// its old one or both. Two that differ are refused.
func Mark(folder, drawer *bool) (*bool, error) {
	if folder == nil {
		return drawer, nil
	}
	if drawer != nil && *drawer != *folder {
		return nil, ErrFolder
	}
	return folder, nil
}

// UnderOldName is err as a request that named the mark `drawer` alone is
// answered: a caller from before ADR-0439 reads the code it knows.
func UnderOldName(err error) error {
	if errors.Is(err, ErrFolder) {
		return ErrDrawer
	}
	return err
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

// NewFolder is the sheet of a page made a folder: the one [NewSheet]
// makes, marked, with a list as its first view.
func NewFolder() Sheet {
	marked := true
	s := NewSheet()
	s.SetMark(&marked)
	return s.AddList(nil)
}

// AddList is s as written over cur: where the write marks a page that
// was not marked and s has no view of [LayoutList], one is put first
// (ADR-0388 decision 1). A page already a folder keeps the views s
// says, so a list someone removed stays removed. A sheet full of views
// is one over [MaxViews] with it, which [Sheet.Check] refuses.
func (s Sheet) AddList(cur *Sheet) Sheet {
	if !s.Marked() || cur != nil && cur.Marked() ||
		slices.ContainsFunc(s.Views, func(v View) bool { return v.Layout == LayoutList }) {
		return s
	}
	id := "list"
	for n := 2; slices.ContainsFunc(s.Views, func(v View) bool { return v.ID == id }); n++ {
		id = "list" + strconv.Itoa(n)
	}
	s.Views = slices.Insert(slices.Clone(s.Views), 0, View{ID: id, Name: "list", Layout: LayoutList})
	return s
}

// Marked says the sheet marks its page a folder.
func (s Sheet) Marked() bool {
	mark := s.mark()
	return mark != nil && *mark
}

// bare says whether s says nothing of what its page is to the pages
// under it: no property for them, no template and no folder mark. Its
// views only say how they are shown (ADR-0410).
func (s Sheet) bare() bool {
	return len(s.Properties) == 0 && s.Template == "" && !s.Marked()
}

// MadeForOwn says whether next, written over cur, is a sheet that does
// not make its page a drawer where a node type is read off the sheet
// (ADR-0410). was is what was said of cur. It is so where next is the
// page's first sheet, or takes a folder's mark away, and gives the pages
// under it nothing; and it stays so until it does. It is never read off
// what a sheet holds alone: a folder with no property holds the same.
func MadeForOwn(was bool, cur *Sheet, next Sheet) bool {
	return next.bare() && (was || cur == nil || cur.Marked())
}

// Keep is s as written over cur: where s says nothing of the folder
// mark or of the page's own properties, cur's stay, so that a writer
// that does not know a field cannot clear it. The template mark is cur's
// whatever s says. A nil cur is a page without a sheet.
func (s Sheet) Keep(cur *Sheet) Sheet {
	mark := s.mark()
	if mark == nil && cur != nil {
		mark = cur.mark()
	}
	s.SetMark(mark)
	s.AsTemplate = cur != nil && cur.AsTemplate
	if cur == nil {
		return s
	}
	if s.Own == nil {
		s.Own = cur.Own
	}
	return s
}

// IsFolder says a page is drawn as a folder: a page whose sheet marks
// it, at any depth (ADR-0439). Screens and bots ask this and nothing
// else.
func IsFolder(kind PageKind, sheet *Sheet) bool {
	return kind == PageKindPage && sheet != nil && sheet.Marked()
}

// HoldsFolder says whether a folder may stand directly under a page of
// this kind and reserved name: not under a file, nor under a page garam
// keeps. What is under the bots' memory is the caller's to know.
func HoldsFolder(kind PageKind, reserved string) bool {
	return kind != PageKindFile && reserved == ""
}

// CheckFolder refuses marking a page that may not be a folder: one of
// another kind, one with a reserved name, a to-do or a schedule, which
// tasked says (ADR-0410), or one where no folder stands, which held
// says: true at the top and under a page that holds folders. A page that
// already has the mark keeps it wherever it is.
func CheckFolder(kind PageKind, reserved string, tasked, held bool, next Sheet, cur *Sheet) error {
	if !next.Marked() || cur != nil && cur.Marked() {
		return nil
	}
	if kind != PageKindPage || reserved != "" || tasked || !held {
		return ErrFolder
	}
	return nil
}

// Tasked says a page with these values is a to-do or a schedule.
func Tasked[V any](values map[PropertyID]V) bool {
	for _, id := range []PropertyID{PropertyAssignee, PropertyStatus, PropertyAccountable, PropertyWhen} {
		if _, ok := values[id]; ok {
			return true
		}
	}
	return false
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

// PageDefinitions are what the values of a page are held to: what
// [Definitions] answers for its parent's sheet, and the page's own
// properties from own, its sheet. Where both define an ID the parent's
// stands.
func PageDefinitions(parent, own *Sheet) Defined {
	out := Definitions(parent)
	if own != nil {
		for _, d := range own.Own {
			if _, ok := out[d.ID]; !ok {
				out[d.ID] = d
			}
		}
	}
	return out
}

// WithoutRemoved is the values of a page whose sheet was old and is
// next, under a page whose sheet is parent, without those of the
// properties of its own that next no longer defines or no longer holds.
// values is not changed.
func WithoutRemoved(values map[PropertyID]json.RawMessage, parent, old, next *Sheet) map[PropertyID]json.RawMessage {
	if old == nil || len(old.Own) == 0 {
		return values
	}
	given, has := Definitions(parent), PageDefinitions(parent, next)
	out := maps.Clone(values)
	for _, d := range old.Own {
		if _, ok := given[d.ID]; ok {
			continue
		}
		v, ok := out[d.ID]
		if !ok {
			continue
		}
		if def, kept := has[d.ID]; kept {
			if _, ok := def.Parse(v); ok {
				continue
			}
		}
		delete(out, d.ID)
	}
	return out
}

// Defined are the properties a page has, by ID.
type Defined map[PropertyID]Definition

// Check refuses a sheet that holds a definition or a view it may not,
// or, where it replaces old, changes the kind of a property old
// defines.
func (s Sheet) Check(old *Sheet) error {
	if len(s.Views) > MaxViews || len(s.Template) > MaxTemplateBytes || !text(s.Template) {
		return ErrSheet
	}
	var was Sheet
	if old != nil {
		was = *old
	}
	if err := checkDefined(s.Properties, was.Properties); err != nil {
		return err
	}
	if err := checkDefined(s.Own, was.Own); err != nil {
		return err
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

// checkDefined refuses a list of definitions a sheet may not hold where
// it replaces old.
func checkDefined(next, old []Definition) error {
	if len(next) > MaxProperties {
		return ErrSheet
	}
	seen := map[PropertyID]bool{}
	for _, d := range next {
		if seen[d.ID] {
			return ErrSheet
		}
		seen[d.ID] = true
		if err := d.check(); err != nil {
			return err
		}
	}
	for _, was := range old {
		i := slices.IndexFunc(next, func(d Definition) bool { return d.ID == was.ID })
		if i >= 0 && next[i].Kind != was.Kind {
			return ErrKindChanged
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
