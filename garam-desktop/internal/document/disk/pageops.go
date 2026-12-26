package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/cowork"
)

// The operations in this file are the page family's on this PC: a page
// is named by its ID and its parent by ID, its title may be empty or
// shared with a sibling, and pages beside each other order by position.

// The causes of a version these operations make, beside the node ones.
const (
	causeValues = "values"
	causeSheet  = "sheet"
	causeRevert = "revert"
)

// visible says whether p is one the page operations show: no reserved
// page and none under the bots' memory.
func (s *Store) visible(p page.Page) bool {
	memory := s.reservedID("memory")
	for range 64 {
		if p.Reserved != "" || p.ID == memory {
			return false
		}
		up, ok := s.pages[p.Parent]
		if !ok {
			return true
		}
		p = up
	}
	return true
}

// inTrash says whether p, or a page it is under, is in the trash.
func (s *Store) inTrash(p page.Page) bool {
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

// pageByID answers the page id the page operations may write.
func (s *Store) pageByID(id string) (page.Page, error) {
	p, ok := s.pages[id]
	if !ok || !s.visible(p) {
		return page.Page{}, document.ErrUnknownNode
	}
	return p, nil
}

func (s *Store) coworkPage(p page.Page, body bool) document.CoworkPage {
	properties := map[string]json.RawMessage{}
	for id, v := range p.Properties {
		properties[string(id)] = v
	}
	sheet := cowork.NewSheet()
	if p.Sheet != nil {
		sheet = *p.Sheet
	}
	// A page always answers its own properties, though it has none.
	if sheet.Own == nil {
		sheet.Own = []cowork.Definition{}
	}
	out := document.CoworkPage{
		ID: p.ID, Title: p.Title, Kind: p.Kind, Properties: properties, Sheet: sheet,
		Order: p.Position, Editor: p.Editor, ChangedAt: p.ChangedAt, Version: p.Version,
		TrashedAt: p.TrashedAt, Role: string(cowork.RoleManage),
	}
	if _, ok := s.pages[p.Parent]; ok {
		out.Parent = p.Parent
	}
	if body {
		out.Body = &p.Body
	}
	out.CommentsState = s.commentsState(p.ID)
	if p.File != nil {
		out.File = &document.CoworkPageFile{Type: p.File.MediaType, Size: int64(p.File.Bytes)}
	}
	return out
}

// siblings are the pages outside the trash under parent, in order.
func (s *Store) siblings(parent string) []page.Page {
	var out []page.Page
	for _, p := range s.pages {
		if p.TrashedAt == nil && s.parentOf(p) == parent && s.visible(p) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b page.Page) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Pages answers every page outside the trash and the bots' memory, or
// those in the trash, without their bodies, in their order. A page under
// one in the trash is in neither: it goes and comes with that one.
func (s *Store) Pages(_ context.Context, trashed bool) ([]document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	out := []document.CoworkPage{}
	for _, p := range s.pages {
		listed := !s.inTrash(p)
		if trashed {
			listed = p.TrashedAt != nil
		}
		if listed && !unlisted(p) && s.visible(p) {
			out = append(out, s.coworkPage(p, false))
		}
	}
	slices.SortFunc(out, func(a, b document.CoworkPage) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// SearchPages answers the pages below under whose title or body holds
// query in any case, the latest change first, without their bodies. The
// trash is searched only where under is in it.
func (s *Store) SearchPages(_ context.Context, under, query string) ([]document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	query, err := document.Query(query)
	if err != nil {
		return nil, err
	}
	top, err := s.pageByID(under)
	if err != nil {
		return nil, err
	}
	trashed, q := s.inTrash(top), strings.ToLower(query)
	found := []page.Page{}
	for _, id := range s.under(top.ID) {
		p := s.pages[id]
		if isTemplate(p) || !s.visible(p) || s.inTrash(p) && !trashed {
			continue
		}
		if strings.Contains(strings.ToLower(p.Title), q) || strings.Contains(strings.ToLower(p.Body), q) {
			found = append(found, p)
		}
	}
	slices.SortFunc(found, func(a, b page.Page) int {
		return cmp.Or(b.ChangedAt.Compare(a.ChangedAt), cmp.Compare(a.ID, b.ID))
	})
	// Cut before a page is drawn, which reads its comments.
	out := []document.CoworkPage{}
	for _, p := range found[:min(len(found), document.SearchResults)] {
		out = append(out, s.coworkPage(p, false))
	}
	return out, nil
}

// Page answers the page id with its body.
func (s *Store) Page(_ context.Context, id string) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	return s.coworkPage(p, true), nil
}

// PageNode answers the page id as a node, one without a title among
// them, which no path names.
func (s *Store) PageNode(_ context.Context, id string) (document.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.Node{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.Node{}, err
	}
	return s.nodeOf(p), nil
}

// keepPage keeps p as its next version, made by cause.
func (s *Store) keepPage(editor, cause string, p page.Page) (document.CoworkPage, error) {
	p.Editor = editor
	p.Version++
	p.ChangedAt = s.now().UTC()
	if err := s.put(p); err != nil {
		return document.CoworkPage{}, err
	}
	// The write may have moved the page's task, which the page as kept
	// says and this one does not. A version holds no task's record.
	p = s.pages[p.ID]
	v := p
	v.Tasks = nil
	if err := s.vault.PutVersion(page.Version{Page: v, Cause: cause, Path: s.pathOf(p.ID), ParentSheet: s.sheetOf(p.Parent)}); err != nil {
		return document.CoworkPage{}, err
	}
	return s.coworkPage(p, true), nil
}

// place puts p under its parent after the sibling after, first where
// empty, and numbers the siblings again.
func (s *Store) place(p *page.Page, after string) error {
	row := slices.DeleteFunc(s.siblings(p.Parent), func(q page.Page) bool { return q.ID == p.ID })
	at := 0
	if after != "" {
		i := slices.IndexFunc(row, func(q page.Page) bool { return q.ID == after })
		if i < 0 {
			return document.ErrUnknownNode
		}
		at = i + 1
	}
	p.Position = at + 1
	for i, q := range row {
		position := i + 1
		if i >= at {
			position++
		}
		if q.Position != position {
			q.Position = position
			if err := s.put(q); err != nil {
				return err
			}
		}
	}
	return nil
}

// CreatePage makes a blank page under parent, the top where empty,
// after the sibling after, first where empty.
func (s *Store) CreatePage(_ context.Context, author, parent, after string) (document.CoworkPage, error) {
	return s.createPage(author, parent, after, nil)
}

// CreateFolder makes a blank folder under parent, the top where empty,
// after the sibling after, first where empty.
func (s *Store) CreateFolder(_ context.Context, author, parent, after string) (document.CoworkPage, error) {
	sheet := cowork.NewFolder()
	return s.createPage(author, parent, after, &sheet)
}

func (s *Store) createPage(author, parent, after string, sheet *cowork.Sheet) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	if err := s.takesPages(parent); err != nil {
		return document.CoworkPage{}, err
	}
	if sheet != nil && sheet.Marked() && !s.holdsFolder(parent) {
		return document.CoworkPage{}, cowork.ErrFolder
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return document.CoworkPage{}, err
	}
	p := page.Page{
		ID: id.String(), Parent: parent, Kind: cowork.PageKind("page"),
		Properties: map[cowork.PropertyID]json.RawMessage{}, Sheet: sheet, Author: author, CreatedAt: s.now().UTC(),
	}
	if err := s.place(&p, after); err != nil {
		return document.CoworkPage{}, err
	}
	return s.keepPage(author, document.VersionCreate, p)
}

// ChangePage writes a page's title, body or both over e.Version.
func (s *Store) ChangePage(_ context.Context, editor, id string, e document.CoworkPageEdit) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	if p.Version != e.Version {
		return document.CoworkPage{}, document.ErrStalePage
	}
	if e.Title != nil {
		if err := cowork.CheckTitle(*e.Title); err != nil {
			return document.CoworkPage{}, err
		}
		p.Title = *e.Title
	}
	if e.Body != nil {
		p.Body = *e.Body
	}
	return s.keepPage(editor, document.VersionEdit, p)
}

// SetPageValues sets and clears values of a page over its latest
// version, each checked against the properties its parent gives it and
// those it keeps to itself.
func (s *Store) SetPageValues(_ context.Context, editor, id string, values map[string]json.RawMessage) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	defs := cowork.PageDefinitions(s.sheetOf(p.Parent), p.Sheet)
	next := maps.Clone(p.Properties)
	if next == nil {
		next = map[cowork.PropertyID]json.RawMessage{}
	}
	for key, raw := range values {
		// A key is a property's ID, so these are the built-in ones: a
		// person's own field of such a name has an ID of its own.
		if err := document.CheckServerProperties(document.Properties{key: raw}, nil, nil, nil); err != nil {
			return document.CoworkPage{}, err
		}
		pid := cowork.PropertyID(key)
		patched, err := defs.Patch(cowork.Values{}, map[cowork.PropertyID]json.RawMessage{pid: raw})
		if err != nil {
			return document.CoworkPage{}, err
		}
		if _, ok := patched[pid]; !ok {
			delete(next, pid)
			continue
		}
		next[pid] = raw
	}
	p.Properties = next
	return s.keepPage(editor, causeValues, p)
}

// SetPageSheet replaces what a page says of its children, over version.
// A property or an option sent without an ID is given one.
func (s *Store) SetPageSheet(_ context.Context, editor, id string, sheet cowork.Sheet, version int) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	if p.Version != version {
		return document.CoworkPage{}, document.ErrStalePage
	}
	sheet = sheet.Keep(p.Sheet)
	if err := cowork.CheckFolder(p.Kind, p.Reserved, cowork.Tasked(p.Properties), s.holdsFolder(s.parentOf(p)), sheet, p.Sheet); err != nil {
		return document.CoworkPage{}, err
	}
	// A page in the trash is turned neither way.
	if s.inTrash(p) && sheet.Marked() != (p.Sheet != nil && p.Sheet.Marked()) {
		return document.CoworkPage{}, cowork.ErrFolder
	}
	sheet = sheet.AddList(p.Sheet)
	// Every page is answered an empty list, which a writer sends back: it
	// is not kept on a sheet that never held one, or a folder that holds
	// nothing would stop being one (see typeOf).
	if len(sheet.Own) == 0 && p.Sheet != nil && p.Sheet.Own == nil {
		sheet.Own = nil
	}
	sheet.Properties = identified(sheet.Properties)
	sheet.Own = identified(sheet.Own)
	if err := sheet.Check(p.Sheet); err != nil {
		return document.CoworkPage{}, err
	}
	p.Properties = cowork.WithoutRemoved(p.Properties, s.sheetOf(p.Parent), p.Sheet, &sheet)
	p.OwnSheet = cowork.MadeForOwn(p.OwnSheet, p.Sheet, sheet)
	p.Sheet = &sheet
	return s.keepPage(editor, causeSheet, p)
}

// identified is defs with an ID on each property and option sent without
// one.
func identified(defs []cowork.Definition) []cowork.Definition {
	out := slices.Clone(defs)
	for i, d := range out {
		if d.ID == "" {
			out[i].ID = cowork.PropertyID(cowork.NewID())
		}
		out[i].Options = slices.Clone(d.Options)
		for j, o := range d.Options {
			if o.ID == "" {
				out[i].Options[j].ID = cowork.NewID()
			}
		}
	}
	return out
}

// MovePage puts a page under parent, the top where empty, after the
// sibling after, first where empty.
func (s *Store) MovePage(_ context.Context, editor, id, parent, after string) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	for at := parent; at != ""; {
		up, err := s.pageByID(at)
		if err != nil {
			return document.CoworkPage{}, err
		}
		if at == id {
			return document.CoworkPage{}, document.ErrIntoItself
		}
		at = up.Parent
	}
	if err := s.takesPages(parent); err != nil {
		return document.CoworkPage{}, err
	}
	if isTemplate(p) && parent != "" {
		return document.CoworkPage{}, cowork.ErrTemplate
	}
	if p.Sheet != nil && cowork.IsFolder(p.Kind, p.Sheet) && !s.holdsFolder(parent) {
		return document.CoworkPage{}, cowork.ErrFolder
	}
	p.Parent = parent
	if err := s.place(&p, after); err != nil {
		return document.CoworkPage{}, err
	}
	return s.keepPage(editor, document.VersionMove, p)
}

// holdsFolder says whether a folder may stand under the page id, the
// top where empty (ADR-0439 decision 6).
func (s *Store) holdsFolder(id string) bool {
	if id == "" {
		return true
	}
	up, err := s.pageByID(id)
	if err != nil {
		return false
	}
	return cowork.HoldsFolder(up.Kind, up.Reserved)
}

// TrashPage moves a page, with what it holds, to the trash.
func (s *Store) TrashPage(_ context.Context, editor, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return err
	}
	at := s.now().UTC()
	p.TrashedAt = &at
	_, err = s.keepPage(editor, document.VersionTrash, p)
	return err
}

// RestorePage brings a page back from the trash to where it was, to the
// top where that is gone or in the trash itself.
func (s *Store) RestorePage(_ context.Context, editor, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return err
	}
	if p.TrashedAt == nil {
		return document.ErrNotTrashed
	}
	if up, ok := s.pages[p.Parent]; !ok || up.TrashedAt != nil {
		p.Parent = ""
	}
	p.TrashedAt = nil
	_, err = s.keepPage(editor, document.VersionRestore, p)
	return err
}

// PurgePage deletes for good a page in the trash and what it holds.
func (s *Store) PurgePage(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return err
	}
	if p.TrashedAt == nil {
		return document.ErrNotTrashed
	}
	ids := []string{id}
	for i := 0; i < len(ids); i++ {
		for kid, q := range s.pages {
			if q.Parent == ids[i] {
				ids = append(ids, kid)
			}
		}
	}
	return s.purge(ctx, ids)
}

// history reads every version of the page id, the first first.
func (s *Store) history(id string) ([]page.Version, error) {
	numbers, err := s.vault.Versions(id)
	if err != nil {
		return nil, err
	}
	slices.Sort(numbers)
	out := make([]page.Version, 0, len(numbers))
	for _, n := range numbers {
		v, err := s.vault.Version(id, n)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// PageVersions answers a page's versions, the first first, with their
// bodies.
func (s *Store) PageVersions(_ context.Context, id string) ([]document.CoworkPageVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	if _, err := s.pageByID(id); err != nil {
		return nil, err
	}
	versions, err := s.history(id)
	if err != nil {
		return nil, err
	}
	out := []document.CoworkPageVersion{}
	for _, v := range versions {
		c := s.coworkPage(v.Page, true)
		out = append(out, document.CoworkPageVersion{
			Version: v.Version, At: v.ChangedAt, Editor: v.Editor, Authors: []string{v.Editor},
			Name: v.Name, Title: v.Title, Body: c.Body, Properties: c.Properties,
		})
	}
	return out, nil
}

func (s *Store) pageVersion(id string, n int) (page.Version, error) {
	v, err := s.vault.Version(id, n)
	if errors.Is(err, fs.ErrNotExist) {
		return page.Version{}, document.ErrUnknownVersion
	}
	return v, err
}

// NamePageVersion puts a name on a version.
func (s *Store) NamePageVersion(_ context.Context, id string, version int, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return err
	}
	if _, err := s.pageByID(id); err != nil {
		return err
	}
	v, err := s.pageVersion(id, version)
	if err != nil {
		return err
	}
	v.Name = name
	return s.vault.PutVersion(v)
}

// under answers the pages below the page id, all the way down.
func (s *Store) under(id string) []string {
	kids := map[string][]string{}
	for kid, q := range s.pages {
		kids[q.Parent] = append(kids[q.Parent], kid)
	}
	out := slices.Clone(kids[id])
	for i := 0; i < len(out); i++ {
		out = append(out, kids[out[i]]...)
	}
	return out
}

// RevertPage takes a page back to a version: its title, body, values,
// sheet and file, as a new version. With under set, the pages below go
// back to that moment too; those made since go to the trash.
func (s *Store) RevertPage(_ context.Context, editor, id string, version int, under bool) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	v, err := s.pageVersion(id, version)
	if err != nil {
		return document.CoworkPage{}, err
	}
	if under {
		if err := s.revertUnder(editor, id, v.ChangedAt); err != nil {
			return document.CoworkPage{}, err
		}
	}
	p.Title, p.Body, p.Properties, p.Sheet, p.File = v.Title, v.Body, v.Properties, v.Sheet, v.File
	p.OwnSheet = v.OwnSheet
	return s.keepPage(editor, causeRevert, p)
}

func (s *Store) revertUnder(editor, id string, at time.Time) error {
	for _, kid := range s.under(id) {
		versions, err := s.history(kid)
		if err != nil {
			return err
		}
		var was *page.Version
		for i := range versions {
			if !versions[i].ChangedAt.After(at) {
				was = &versions[i]
			}
		}
		p := s.pages[kid]
		if was == nil {
			// Made since: a page with no history before then goes to the
			// trash, one already there stays.
			if len(versions) > 0 && p.TrashedAt == nil {
				now := s.now().UTC()
				p.TrashedAt = &now
				if _, err := s.keepPage(editor, causeRevert, p); err != nil {
					return err
				}
			}
			continue
		}
		p.Title, p.Body, p.Properties, p.Sheet, p.File, p.TrashedAt = was.Title, was.Body, was.Properties, was.Sheet, was.File, was.TrashedAt
		p.OwnSheet = was.OwnSheet
		if _, err := s.keepPage(editor, causeRevert, p); err != nil {
			return err
		}
	}
	return nil
}

// TakeBackPage takes back what who changed since the version since. A
// title, a body or a value goes back to how it stood then where who was
// the last to change it; one somebody else changed after stays.
func (s *Store) TakeBackPage(_ context.Context, editor, id, who string, since int) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	base, err := s.pageVersion(id, since)
	if err != nil {
		return document.CoworkPage{}, err
	}
	versions, err := s.history(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	var title, body string
	values := map[cowork.PropertyID]string{}
	before := base.Page
	for _, v := range versions {
		if v.Version <= since {
			continue
		}
		if v.Title != before.Title {
			title = v.Editor
		}
		if v.Body != before.Body {
			body = v.Editor
		}
		for _, pid := range propertyIDs(before.Properties, v.Properties) {
			if !reflect.DeepEqual(before.Properties[pid], v.Properties[pid]) {
				values[pid] = v.Editor
			}
		}
		before = v.Page
	}
	if title == who {
		p.Title = base.Title
	}
	if body == who {
		p.Body = base.Body
	}
	next := maps.Clone(p.Properties)
	if next == nil {
		next = map[cowork.PropertyID]json.RawMessage{}
	}
	for pid, last := range values {
		if last != who {
			continue
		}
		if was, ok := base.Properties[pid]; ok {
			next[pid] = was
		} else {
			delete(next, pid)
		}
	}
	p.Properties = next
	return s.keepPage(editor, causeRevert, p)
}

func propertyIDs(a, b map[cowork.PropertyID]json.RawMessage) []cowork.PropertyID {
	all := maps.Clone(a)
	if all == nil {
		all = map[cowork.PropertyID]json.RawMessage{}
	}
	maps.Copy(all, b)
	return slices.Collect(maps.Keys(all))
}

// QueryPageView answers a page's children as its view of layout filters
// and sorts them, and in their order where its sheet has no such view.
func (s *Store) QueryPageView(_ context.Context, id string, layout cowork.Layout, sort *cowork.SortKey) ([]document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	p, err := s.pageByID(id)
	if err != nil {
		return nil, err
	}
	kids := s.siblings(id)
	defs := cowork.Definitions(p.Sheet)
	sheet := cowork.NewSheet()
	if p.Sheet != nil {
		sheet = *p.Sheet
	}
	view := cowork.View{ID: string(layout), Layout: layout}
	if i := slices.IndexFunc(sheet.Views, func(v cowork.View) bool { return v.Layout == layout }); i >= 0 {
		view = sheet.Views[i]
	}
	query := cowork.Query{Filter: view.Filter, Sort: view.Sort}
	if sort != nil {
		query.Sort = []cowork.SortKey{*sort}
	}
	if len(query.Filter) > 0 || len(query.Sort) > 0 {
		compiled, err := query.Compile(defs, cowork.Context{})
		if err != nil {
			return nil, err
		}
		rows := make([]cowork.Row, 0, len(kids))
		for n, k := range kids {
			values := cowork.Values{}
			for pid, raw := range k.Properties {
				if d, ok := defs[pid]; ok {
					if v, ok := d.Parse(raw); ok {
						values[pid] = v
					}
				}
			}
			row := cowork.Row{
				ID: k.ID, Title: k.Title, Position: position(n), Values: values,
				Changed: k.ChangedAt, Size: int64(len(k.Body)), Type: string(k.Kind),
			}
			if k.File != nil {
				row.Size, row.Type = int64(k.File.Bytes), k.File.MediaType
			}
			rows = append(rows, row)
		}
		ordered := []page.Page{}
		for _, row := range compiled.Apply(rows) {
			ordered = append(ordered, s.pages[row.ID])
		}
		kids = ordered
	}
	out := []document.CoworkPage{}
	for _, k := range kids {
		out = append(out, s.coworkPage(k, false))
	}
	return out, nil
}

// position is a row's place as text that sorts in the same order.
func position(n int) string {
	const width = 8
	b := []byte("00000000")
	for i := width - 1; i >= 0 && n > 0; i-- {
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b)
}
