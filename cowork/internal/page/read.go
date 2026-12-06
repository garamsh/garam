package page

import (
	"context"

	"github.com/garamsh/garam/cowork/internal/platform"
)

// maxChecksPerAsk is how many pairs the platform answers in one
// permission check request.
const maxChecksPerAsk = 50

// List answers the pages the caller may read, of a tree the caller may
// read: the platform allows it and the caller is on its reader list. A
// page it may not read is left out, and so are the pages beneath it,
// which the tree would otherwise show without their place.
func (s *service) List(ctx context.Context, caller platform.Caller, org string) ([]Page, error) {
	if err := platform.Require(ctx, s.platform, caller, org, platform.Check{Action: platform.ActionPageRead}); err != nil {
		return nil, err
	}
	pages, err := s.repo.List(ctx, org)
	if err != nil {
		return nil, err
	}
	readable := make(map[string]bool, len(pages))
	for start := 0; start < len(pages); start += maxChecksPerAsk {
		batch := pages[start:min(start+maxChecksPerAsk, len(pages))]
		checks := make([]platform.Check, len(batch))
		for i, p := range batch {
			checks[i] = platform.OnPage(platform.ActionPageRead, p.ID).AsProbe()
		}
		allowed, err := s.platform.Allowed(ctx, caller, org, checks)
		if err != nil {
			return nil, err
		}
		for i, p := range batch {
			readable[p.ID] = allowed[i]
		}
	}
	byID := make(map[string]Page, len(pages))
	for _, p := range pages {
		byID[p.ID] = p
	}
	visible := func(p Page) bool {
		for {
			if !readable[p.ID] || !listed(byID, p, caller) {
				return false
			}
			if p.Parent == "" {
				return true
			}
			p = byID[p.Parent]
		}
	}
	var out []Page
	for _, p := range pages {
		if visible(p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// Get answers one page the caller may read.
func (s *service) Get(ctx context.Context, caller platform.Caller, org, id string) (Page, error) {
	if err := nameable(org, id); err != nil {
		return Page{}, err
	}
	if err := platform.Require(ctx, s.platform, caller, org, platform.OnPage(platform.ActionPageRead, id)); err != nil {
		return Page{}, err
	}
	return s.listedDocument(ctx, caller, org, id)
}

// root answers the top of the tree p sits in. A document beneath
// another takes its parent's scope, team and reader list, so the list
// that restricts it is the root's (ADR-0215 §4). A parent the map does
// not hold ends the walk.
func root(byID map[string]Page, p Page) Page {
	for p.Parent != "" {
		above, ok := byID[p.Parent]
		if !ok {
			break
		}
		p = above
	}
	return p
}

// listed reports whether the caller is on the reader list of p, which
// is the root's.
func listed(byID map[string]Page, p Page, caller platform.Caller) bool {
	return root(byID, p).onList(caller.GRN)
}

// listedDocument answers the page the caller is on the reader list of,
// and ErrNotOnList for one it is not. The platform's decision is the
// caller's to have asked first: this narrows it and grants nothing.
func (s *service) listedDocument(ctx context.Context, caller platform.Caller, org, id string) (Page, error) {
	p, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return Page{}, err
	}
	if p.Scope != ScopeMine {
		return p, nil
	}
	top := p
	for top.Parent != "" {
		if top, err = s.repo.Get(ctx, org, top.Parent); err != nil {
			return Page{}, err
		}
	}
	if !top.onList(caller.GRN) {
		return Page{}, ErrNotOnList
	}
	return p, nil
}

// readableDocument is the page named by id read as listedDocument
// reads it, after asking the platform to read it as well.
func (s *service) readableDocument(ctx context.Context, caller platform.Caller, org, id string) (Page, error) {
	if err := platform.Require(ctx, s.platform, caller, org, platform.OnPage(platform.ActionPageRead, id)); err != nil {
		return Page{}, err
	}
	return s.listedDocument(ctx, caller, org, id)
}
