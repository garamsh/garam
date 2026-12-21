package app

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
)

// PageStore is the personal Cowork's pages, addressed by ID.
type PageStore interface {
	Pages(ctx context.Context, trashed bool) ([]document.CoworkPage, error)
	Page(ctx context.Context, id string) (document.CoworkPage, error)
	CreatePage(ctx context.Context, author, parent, after string) (document.CoworkPage, error)
	ChangePage(ctx context.Context, editor, id string, edit document.CoworkPageEdit) (document.CoworkPage, error)
	SetPageValues(ctx context.Context, editor, id string, values map[string]json.RawMessage) (document.CoworkPage, error)
	SetPageSheet(ctx context.Context, editor, id string, sheet cowork.Sheet, version int) (document.CoworkPage, error)
	MovePage(ctx context.Context, editor, id, parent, after string) (document.CoworkPage, error)
	TrashPage(ctx context.Context, editor, id string) error
	RestorePage(ctx context.Context, editor, id string) error
	PurgePage(ctx context.Context, id string) error
	PageVersions(ctx context.Context, id string) ([]document.CoworkPageVersion, error)
	NamePageVersion(ctx context.Context, id string, version int, name string) error
	RevertPage(ctx context.Context, editor, id string, version int, under bool) (document.CoworkPage, error)
	TakeBackPage(ctx context.Context, editor, id, who string, since int) (document.CoworkPage, error)
	QueryPageView(ctx context.Context, id string, layout cowork.Layout) ([]document.CoworkPage, error)
	// Notice is why the old notes cannot be opened, empty where they
	// can, and Damaged names the files that did not open.
	Notice() string
	Damaged() error
	// Node is the page as the bots and the node screens read it.
	Node(ctx context.Context, id string) (document.Node, error)
}

// OrgPages is an organization's pages as the signed-in person reads and
// writes them.
type OrgPages interface {
	OrgPages(ctx context.Context, org string, trashed bool) ([]document.CoworkPage, error)
	OrgPage(ctx context.Context, org, id string) (document.CoworkPage, error)
	OrgCreatePage(ctx context.Context, org, parent, after string) (document.CoworkPage, error)
	OrgChangePage(ctx context.Context, org, id string, edit document.CoworkPageEdit) (document.CoworkPage, error)
	OrgSetPageValues(ctx context.Context, org, id string, values map[string]json.RawMessage) (document.CoworkPage, error)
	OrgSetPageSheet(ctx context.Context, org, id string, sheet cowork.Sheet, version int) (document.CoworkPage, error)
	OrgMovePage(ctx context.Context, org, id, parent, after string) (document.CoworkPage, error)
	OrgTrashPage(ctx context.Context, org, id string) error
	OrgRestorePage(ctx context.Context, org, id string) error
	OrgPageVersions(ctx context.Context, org, id string) ([]document.CoworkPageVersion, error)
	OrgNamePageVersion(ctx context.Context, org, id string, version int, name string) error
	OrgRevertPage(ctx context.Context, org, id string, version int, under bool) (document.CoworkPage, error)
	OrgTakeBackPage(ctx context.Context, org, id, who string, since int) (document.CoworkPage, error)
	OrgQueryPageView(ctx context.Context, org, id string, layout cowork.Layout) ([]document.CoworkPage, error)
}

// CoworkPageService is what the page's CoworkPort calls: the pages of
// the person's own space, whose ID is empty, or of an organization.
type CoworkPageService struct {
	own  PageStore
	orgs OrgPages
	// changes tells the page and wakes the bots a write of the person's
	// own space calls on.
	changes *CoworkService
}

// NewCoworkPageService returns the service over both spaces' pages.
func NewCoworkPageService(own PageStore, orgs OrgPages, changes *CoworkService) *CoworkPageService {
	return &CoworkPageService{own: own, orgs: orgs, changes: changes}
}

// CoworkNotices are what the person is told of their own Cowork: why
// old notes cannot be opened, and which files are damaged.
type CoworkNotices struct {
	Notice  string `json:"notice"`
	Damaged string `json:"damaged"`
}

// Notices answers what is wrong with the personal Cowork.
func (s *CoworkPageService) Notices() CoworkNotices {
	out := CoworkNotices{Notice: s.own.Notice()}
	if err := s.own.Damaged(); err != nil {
		out.Damaged = err.Error()
	}
	return out
}

// written writes a page of the person's own space: it tells the page
// and wakes the bots the write newly calls on.
func (s *CoworkPageService) written(ctx context.Context, id string, write func() (document.CoworkPage, error)) (document.CoworkPage, error) {
	// A page the node screens do not show, one with no title, calls on
	// no bot.
	before, readErr := s.own.Node(ctx, id)
	p, err := write()
	if err != nil {
		return p, err
	}
	s.changes.changed(p.ID, nil)
	if n, err := s.own.Node(ctx, p.ID); err == nil {
		var was *document.Node
		if readErr == nil {
			was = &before
		}
		if s.changes.chats != nil {
			bottool.WakePersonal(ctx, s.changes.chats, s.changes.participants, participant.OwnerID, "", n, document.Wakes(was, n))
		}
	}
	return p, nil
}

// Pages answers every page of space outside the trash, or those in it,
// without their bodies.
func (s *CoworkPageService) Pages(ctx context.Context, space string, trashed bool) ([]document.CoworkPage, error) {
	if space == "" {
		return s.own.Pages(ctx, trashed)
	}
	return s.orgs.OrgPages(ctx, space, trashed)
}

// Page answers a page with its body.
func (s *CoworkPageService) Page(ctx context.Context, space, id string) (document.CoworkPage, error) {
	if space == "" {
		return s.own.Page(ctx, id)
	}
	return s.orgs.OrgPage(ctx, space, id)
}

// Create makes a blank page under parent after the sibling after.
func (s *CoworkPageService) Create(ctx context.Context, space, parent, after string) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgCreatePage(ctx, space, parent, after)
	}
	return s.written(ctx, "", func() (document.CoworkPage, error) {
		return s.own.CreatePage(ctx, participant.OwnerID, parent, after)
	})
}

// Change writes a page's title, body or both over the version named.
func (s *CoworkPageService) Change(ctx context.Context, space, id string, edit document.CoworkPageEdit) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgChangePage(ctx, space, id, edit)
	}
	return s.written(ctx, id, func() (document.CoworkPage, error) {
		return s.own.ChangePage(ctx, participant.OwnerID, id, edit)
	})
}

// SetValues sets and clears a page's values.
func (s *CoworkPageService) SetValues(ctx context.Context, space, id string, values map[string]json.RawMessage) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgSetPageValues(ctx, space, id, values)
	}
	return s.written(ctx, id, func() (document.CoworkPage, error) {
		return s.own.SetPageValues(ctx, participant.OwnerID, id, values)
	})
}

// SetSheet replaces what a page says of its children, over version.
func (s *CoworkPageService) SetSheet(ctx context.Context, space, id string, sheet cowork.Sheet, version int) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgSetPageSheet(ctx, space, id, sheet, version)
	}
	return s.written(ctx, id, func() (document.CoworkPage, error) {
		return s.own.SetPageSheet(ctx, participant.OwnerID, id, sheet, version)
	})
}

// Move puts a page under parent after the sibling after.
func (s *CoworkPageService) Move(ctx context.Context, space, id, parent, after string) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgMovePage(ctx, space, id, parent, after)
	}
	return s.written(ctx, id, func() (document.CoworkPage, error) {
		return s.own.MovePage(ctx, participant.OwnerID, id, parent, after)
	})
}

// Trash moves a page to the trash.
func (s *CoworkPageService) Trash(ctx context.Context, space, id string) error {
	if space != "" {
		return s.orgs.OrgTrashPage(ctx, space, id)
	}
	err := s.own.TrashPage(ctx, participant.OwnerID, id)
	s.changes.changed(id, err)
	return err
}

// Restore brings a page back from the trash.
func (s *CoworkPageService) Restore(ctx context.Context, space, id string) error {
	if space != "" {
		return s.orgs.OrgRestorePage(ctx, space, id)
	}
	err := s.own.RestorePage(ctx, participant.OwnerID, id)
	s.changes.changed(id, err)
	return err
}

// Purge deletes for good a page of the person's own trash. An
// organization's is deleted by the node operation that takes an ID.
func (s *CoworkPageService) Purge(ctx context.Context, id string) error {
	err := s.own.PurgePage(ctx, id)
	s.changes.changed(id, err)
	return err
}

// Versions answers a page's versions, the first first.
func (s *CoworkPageService) Versions(ctx context.Context, space, id string) ([]document.CoworkPageVersion, error) {
	if space == "" {
		return s.own.PageVersions(ctx, id)
	}
	return s.orgs.OrgPageVersions(ctx, space, id)
}

// NameVersion puts a name on a version.
func (s *CoworkPageService) NameVersion(ctx context.Context, space, id string, version int, name string) error {
	if space == "" {
		return s.own.NamePageVersion(ctx, id, version, name)
	}
	return s.orgs.OrgNamePageVersion(ctx, space, id, version, name)
}

// Revert takes a page, and with under the pages below it, back to a
// version.
func (s *CoworkPageService) Revert(ctx context.Context, space, id string, version int, under bool) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgRevertPage(ctx, space, id, version, under)
	}
	return s.written(ctx, id, func() (document.CoworkPage, error) {
		return s.own.RevertPage(ctx, participant.OwnerID, id, version, under)
	})
}

// TakeBack takes back what who changed since the version since.
func (s *CoworkPageService) TakeBack(ctx context.Context, space, id, who string, since int) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgTakeBackPage(ctx, space, id, who, since)
	}
	return s.written(ctx, id, func() (document.CoworkPage, error) {
		return s.own.TakeBackPage(ctx, participant.OwnerID, id, who, since)
	})
}

// QueryView answers a page's children as its view of layout has them.
func (s *CoworkPageService) QueryView(ctx context.Context, space, id string, layout cowork.Layout) ([]document.CoworkPage, error) {
	if space == "" {
		return s.own.QueryPageView(ctx, id, layout)
	}
	return s.orgs.OrgQueryPageView(ctx, space, id, layout)
}
