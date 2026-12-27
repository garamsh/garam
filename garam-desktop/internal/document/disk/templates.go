package disk

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/cowork"
)

// A template is a page whose sheet says so (ADR-0436). It is at the top,
// holds no pages, and is read by its ID, listed by Templates and found
// in the trash alone.

// isTemplate says p is a template.
func isTemplate(p page.Page) bool { return p.Sheet != nil && p.Sheet.AsTemplate }

// unlisted says p is a template outside the trash, which no list of
// pages holds and no path names.
func unlisted(p page.Page) bool { return isTemplate(p) && p.TrashedAt == nil }

// Templates answers the templates outside the trash, by title, without
// their bodies.
func (s *Store) Templates(_ context.Context) ([]document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return nil, err
	}
	out := []document.CoworkPage{}
	for _, p := range s.pages {
		if isTemplate(p) && !s.inTrash(p) && s.visible(p) {
			out = append(out, s.coworkPage(p, false))
		}
	}
	slices.SortFunc(out, func(a, b document.CoworkPage) int {
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// SaveTemplate makes a template of the page id: a top page with its
// kind, title, body and property definitions and nothing else. A file
// and a page in the trash are not saved.
func (s *Store) SaveTemplate(_ context.Context, author, id string) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	src, err := s.pageByID(id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	if src.Kind == cowork.PageKindFile || s.inTrash(src) {
		return document.CoworkPage{}, cowork.ErrTemplate
	}
	sheet := definitionsOf(src.Sheet)
	sheet.AsTemplate = true
	p, err := s.pageFrom(author, "", src)
	if err != nil {
		return document.CoworkPage{}, err
	}
	// Its definitions never make it a drawer to the node operations.
	p.Sheet, p.OwnSheet = &sheet, true
	// It is in no list, so it goes last and renumbers nothing.
	p.Position = len(s.childIDs("")) + 1
	return s.keepPage(author, document.VersionCreate, p)
}

// StartTemplate makes an ordinary page from a template under parent, the
// top where empty, after the sibling after, first where empty.
func (s *Store) StartTemplate(_ context.Context, author, template, parent, after string) (document.CoworkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Locked(); err != nil {
		return document.CoworkPage{}, err
	}
	tpl, err := s.pageByID(template)
	if err != nil {
		return document.CoworkPage{}, err
	}
	if !isTemplate(tpl) || s.inTrash(tpl) {
		return document.CoworkPage{}, cowork.ErrTemplate
	}
	if err := s.takesPages(parent); err != nil {
		return document.CoworkPage{}, err
	}
	p, err := s.pageFrom(author, parent, tpl)
	if err != nil {
		return document.CoworkPage{}, err
	}
	if len(tpl.Sheet.Properties) > 0 || len(tpl.Sheet.Own) > 0 {
		sheet := definitionsOf(tpl.Sheet)
		p.Sheet, p.OwnSheet = &sheet, cowork.MadeForOwn(false, nil, sheet)
	}
	if err := s.place(&p, after); err != nil {
		return document.CoworkPage{}, err
	}
	return s.keepPage(author, document.VersionCreate, p)
}

// pageFrom is a new page under parent with src's kind, title and body.
func (s *Store) pageFrom(author, parent string, src page.Page) (page.Page, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return page.Page{}, err
	}
	return page.Page{
		ID: id.String(), Parent: parent, Kind: src.Kind, Title: src.Title, Body: src.Body,
		Properties: map[cowork.PropertyID]json.RawMessage{}, Author: author, CreatedAt: s.now().UTC(),
	}, nil
}

// takesPages refuses a parent no page may be made or moved under: one
// that is not there, and a template.
func (s *Store) takesPages(parent string) error {
	if parent == "" {
		return nil
	}
	up, err := s.pageByID(parent)
	if err != nil {
		return err
	}
	if isTemplate(up) {
		return cowork.ErrTemplate
	}
	return nil
}

// definitionsOf is a new sheet with from's property definitions, those
// of its children and its own.
func definitionsOf(from *cowork.Sheet) cowork.Sheet {
	sheet := cowork.NewSheet()
	if from != nil {
		sheet.Properties = append(sheet.Properties, from.Properties...)
		sheet.Own = slices.Clone(from.Own)
	}
	return sheet
}
