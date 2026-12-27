package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

var _ document.TaskPages = (*Store)(nil)

// taskOf is the task a page's built-in values say it is. A task from
// before its asker was kept was asked for by the page's author.
func taskOf(p page.Page) cowork.Task {
	str := func(id cowork.PropertyID) string {
		var s string
		_ = json.Unmarshal(p.Properties[id], &s)
		return s
	}
	t := cowork.Task{
		Status: cowork.Status(str(cowork.PropertyStatus)), Assignee: str(cowork.PropertyAssignee),
		Accountable: str(cowork.PropertyAccountable), Next: str(cowork.PropertyNext),
		RequestedBy: str(cowork.PropertyRequestedBy),
	}
	if t.Is() && t.RequestedBy == "" {
		t.RequestedBy = p.Author
	}
	return t
}

// setTask puts t's values on the page, taking away each it has none of.
func setTask(p *page.Page, t cowork.Task) {
	values := map[cowork.PropertyID]json.RawMessage{}
	for id, v := range p.Properties {
		values[id] = v
	}
	for id, v := range map[cowork.PropertyID]string{
		cowork.PropertyStatus: string(t.Status), cowork.PropertyAssignee: t.Assignee,
		cowork.PropertyAccountable: t.Accountable, cowork.PropertyNext: t.Next,
		cowork.PropertyRequestedBy: t.RequestedBy,
	} {
		if v == "" {
			delete(values, id)
			continue
		}
		values[id] = raw(v)
	}
	p.Properties = values
}

// recordOf is what is kept beside the page.
func recordOf(p page.Page) (document.TaskRecord, error) {
	var r document.TaskRecord
	if len(p.Tasks) == 0 {
		return r, nil
	}
	if err := json.Unmarshal(p.Tasks, &r); err != nil {
		return r, errorx.Wrap(err, "read a page's task")
	}
	return r, nil
}

func setRecord(p *page.Page, r document.TaskRecord) error {
	data, err := json.Marshal(r)
	if err != nil {
		return errorx.Wrap(err, "keep a page's task")
	}
	if string(data) == "{}" {
		data = nil
	}
	p.Tasks = data
	return nil
}

// written applies what the personal Cowork's tasks say of a write of p
// that is no move (document.TaskRecord.Written). Every write of a page's
// values or body passes it.
func (s *Store) written(p *page.Page) error {
	was := s.pages[p.ID]
	r, err := recordOf(*p)
	if err != nil {
		return err
	}
	var mentions []string
	had := document.Mentions(was.Body)
	for _, who := range document.Mentions(p.Body) {
		if !slices.Contains(had, who) {
			mentions = append(mentions, who)
		}
	}
	before := taskOf(was)
	now, err := r.Written(before, taskOf(*p), mentions, p.Editor, p.ChangedAt)
	if err != nil {
		return err
	}
	if now != taskOf(*p) {
		setTask(p, now)
	}
	if v, ok := was.Properties[cowork.PropertyOrigin]; ok {
		if p.Properties == nil {
			p.Properties = map[cowork.PropertyID]json.RawMessage{}
		}
		p.Properties[cowork.PropertyOrigin] = v
	} else {
		delete(p.Properties, cowork.PropertyOrigin)
	}
	return setRecord(p, r)
}

// within says whether the page is the bots' memory, whose ID is memory,
// or under it.
func (s *Store) within(p page.Page, memory string) bool {
	for range 64 {
		if p.ID == memory {
			return true
		}
		up, ok := s.pages[p.Parent]
		if !ok {
			return false
		}
		p = up
	}
	return false
}

// trashed says whether the page or one above it is in the trash.
func (s *Store) trashed(p page.Page) bool {
	for range 64 {
		if p.TrashedAt != nil {
			return true
		}
		up, ok := s.pages[p.Parent]
		if !ok {
			return false
		}
		p = up
	}
	return false
}

func (s *Store) taskPage(p page.Page) (document.TaskPage, error) {
	r, err := recordOf(p)
	if err != nil {
		return document.TaskPage{}, err
	}
	out := document.TaskPage{
		ID: p.ID, Title: p.Title, Body: p.Body, Kind: p.Kind, Task: taskOf(p), Trashed: s.trashed(p), Record: r,
		Version: p.Version,
	}
	if v, ok := p.Properties[cowork.PropertyDue]; ok {
		var d document.TaskDate
		if json.Unmarshal(v, &d) == nil && d.Start != "" {
			out.Due = &d
		}
	}
	_ = json.Unmarshal(p.Properties[cowork.PropertyOrigin], &out.Origin)
	return out, nil
}

// held answers the page id a task may be on.
func (s *Store) held(id string) (page.Page, error) {
	p, ok := s.pages[id]
	if !ok || p.Reserved != "" || s.within(p, s.reservedID("memory")) {
		return page.Page{}, document.ErrUnknownNode
	}
	return p, nil
}

// TaskPages implements document.TaskPages.
func (s *Store) TaskPages(_ context.Context) ([]document.TaskPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	out := []document.TaskPage{}
	memory := s.reservedID("memory")
	for _, p := range s.pages {
		if len(p.Tasks) == 0 && !taskOf(p).Is() || isTemplate(p) || p.Reserved != "" || s.within(p, memory) || s.trashed(p) {
			continue
		}
		t, err := s.taskPage(p)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// TaskPage implements document.TaskPages.
func (s *Store) TaskPage(_ context.Context, id string) (document.TaskPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.TaskPage{}, err
	}
	p, err := s.held(id)
	if err != nil {
		return document.TaskPage{}, err
	}
	return s.taskPage(p)
}

// versionWrites are who wrote the kept versions of a page, as its version
// of a number found them.
type versionWrites struct {
	version int
	writes  []document.PageWrite
}

func (s *Store) versionWrites(p page.Page) (versionWrites, error) {
	numbers, err := s.vault.Versions(p.ID)
	if err != nil {
		return versionWrites{}, err
	}
	out := versionWrites{version: p.Version}
	for _, number := range numbers {
		v, err := s.version(p.ID, number)
		if err != nil {
			return versionWrites{}, err
		}
		out.writes = append(out.writes, document.PageWrite{By: v.Editor, At: v.At})
	}
	return out, nil
}

// Writes implements document.TaskPages.
func (s *Store) Writes(_ context.Context, id string) ([]document.PageWrite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	p, err := s.held(id)
	if err != nil {
		return nil, err
	}
	was, read := s.writes[id]
	if !read || was.version != p.Version {
		if was, err = s.versionWrites(p); err != nil {
			return nil, err
		}
		s.writes[id] = was
	}
	// Older versions than are kept were at least its author's.
	writes := append([]document.PageWrite{{By: p.Author, At: p.CreatedAt}, {By: p.Editor, At: p.ChangedAt}}, was.writes...)
	return slices.DeleteFunc(writes, func(w document.PageWrite) bool { return w.By == garamAuthor }), nil
}

// ChangeTaskPage implements document.TaskPages. A change of the page's
// values or body is its next version, and one of its record alone is
// none.
func (s *Store) ChangeTaskPage(_ context.Context, editor, id string, change func(*document.TaskPage) error) (document.TaskPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.TaskPage{}, err
	}
	p, err := s.held(id)
	if err != nil {
		return document.TaskPage{}, err
	}
	return s.changeTask(editor, p, document.VersionEdit, change)
}

// MakeTaskPage implements document.TaskPages.
func (s *Store) MakeTaskPage(_ context.Context, author, id, parent, title, body string, change func(*document.TaskPage) error) (document.TaskPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.TaskPage{}, err
	}
	if p, ok := s.pages[id]; ok && id != "" {
		return s.taskPage(p)
	}
	// The rules are the page family's: any page holds pages, and a title
	// may be empty or hold any character of a line.
	if err := cowork.CheckTitle(title); err != nil {
		return document.TaskPage{}, err
	}
	if err := document.BodyOf(document.NodePage, body); err != nil {
		return document.TaskPage{}, err
	}
	if parent != "" {
		up, err := s.held(parent)
		if err != nil {
			return document.TaskPage{}, err
		}
		if s.trashed(up) {
			return document.TaskPage{}, document.ErrReserved
		}
		if isTemplate(up) {
			return document.TaskPage{}, cowork.ErrTemplate
		}
	}
	p := page.Page{
		ID: cmp.Or(id, uuid.NewString()), Parent: parent, Position: len(s.childIDs(parent)) + 1, Kind: cowork.PageKindPage,
		Title: s.freeTitle(parent, title), Body: body, Properties: map[cowork.PropertyID]json.RawMessage{},
		Author: author, CreatedAt: s.now().UTC(),
	}
	return s.changeTask(author, p, document.VersionCreate, change)
}

// freeTitle is title, numbered where a page beside it has it already,
// so that the node view still tells the two apart by path. An empty
// title names no path and is left so.
func (s *Store) freeTitle(parent, title string) string {
	if title == "" {
		return ""
	}
	taken := map[string]bool{}
	for _, kid := range s.childIDs(parent) {
		if q := s.pages[kid]; !unlisted(q) {
			taken[q.Title] = true
		}
	}
	try := title
	for i := 2; taken[try]; i++ {
		suffix := " (" + strconv.Itoa(i) + ")"
		try = document.CutName(title, cowork.MaxTitleRunes-len(suffix)) + suffix
	}
	return try
}

// changeTask runs change on p and keeps what it leaves; the caller
// holds the store.
func (s *Store) changeTask(editor string, p page.Page, cause string, change func(*document.TaskPage) error) (document.TaskPage, error) {
	t, err := s.taskPage(p)
	if err != nil {
		return document.TaskPage{}, err
	}
	was := t
	if err := change(&t); err != nil {
		return document.TaskPage{}, err
	}
	if err := setRecord(&p, t.Record); err != nil {
		return document.TaskPage{}, err
	}
	versioned := t.Task != was.Task || t.Body != was.Body || t.Origin != was.Origin ||
		!reflect.DeepEqual(t.Due, was.Due) || cause == document.VersionCreate
	if versioned {
		if t.Body != was.Body {
			if err := document.BodyOf(document.NodePage, t.Body); err != nil {
				return document.TaskPage{}, err
			}
			p.Body = t.Body
		}
		setTask(&p, t.Task)
		if t.Due != nil {
			p.Properties[cowork.PropertyDue] = raw(t.Due)
		}
		if t.Origin != "" {
			p.Properties[cowork.PropertyOrigin] = raw(t.Origin)
		}
		p.Editor, p.Version, p.ChangedAt = editor, p.Version+1, s.now().UTC()
	}
	if err := s.seal(p); err != nil {
		return document.TaskPage{}, err
	}
	if versioned {
		v := page.Version{Page: p, Cause: cause, Path: s.pathOf(p.ID), ParentSheet: s.sheetOf(p.Parent)}
		v.Tasks = nil
		if err := s.vault.PutVersion(v); err != nil {
			return document.TaskPage{}, err
		}
	}
	return s.taskPage(p)
}
