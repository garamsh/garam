package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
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
	QueryPageView(ctx context.Context, id string, layout cowork.Layout, sort *cowork.SortKey) ([]document.CoworkPage, error)
	CreateFolder(ctx context.Context, author, parent, after string) (document.CoworkPage, error)
	SearchPages(ctx context.Context, under, query string) ([]document.CoworkPage, error)
	Templates(ctx context.Context) ([]document.CoworkPage, error)
	SaveTemplate(ctx context.Context, author, id string) (document.CoworkPage, error)
	StartTemplate(ctx context.Context, author, template, parent, after string) (document.CoworkPage, error)
	// Locked is why the Cowork takes no writing, nil where it is open,
	// Unlock asks the keychain for its key again, and Damaged names the
	// files that did not open.
	Locked() error
	Unlock(ctx context.Context) error
	Damaged() error
}

// OrgPages is an organization's pages as the signed-in person reads and
// writes them.
type OrgPages interface {
	OrgPages(ctx context.Context, org string, trashed bool) (document.CoworkPageList, error)
	OrgPageChildren(ctx context.Context, org, parent string) ([]document.CoworkPage, error)
	OrgPage(ctx context.Context, org, id string) (document.CoworkPage, error)
	OrgCreatePage(ctx context.Context, org, parent, after string) (document.CoworkPage, error)
	OrgChangePage(ctx context.Context, org, id string, edit document.CoworkPageEdit) (document.CoworkPage, error)
	OrgSetPageValues(ctx context.Context, org, id string, values map[string]json.RawMessage) (document.CoworkPage, error)
	OrgSetPageSheet(ctx context.Context, org, id string, sheet cowork.Sheet, version int) (document.CoworkPage, error)
	OrgMovePage(ctx context.Context, org, id, parent, after, confirmed string) (document.CoworkPage, error)
	OrgPreviewMove(ctx context.Context, org, id, parent, after string) (document.CoworkMoveEffect, error)
	OrgMenu(ctx context.Context, org string) (document.CoworkMenu, error)
	OrgChangeMenu(ctx context.Context, org string, patch document.CoworkMenuPatch) (document.CoworkMenu, error)
	OrgTrashPage(ctx context.Context, org, id string) error
	OrgRestorePage(ctx context.Context, org, id string) error
	OrgPageVersions(ctx context.Context, org, id string) ([]document.CoworkPageVersion, error)
	OrgNamePageVersion(ctx context.Context, org, id string, version int, name string) error
	OrgRevertPage(ctx context.Context, org, id string, version int, under bool) (document.CoworkPage, error)
	OrgTakeBackPage(ctx context.Context, org, id, who string, since int) (document.CoworkPage, error)
	OrgQueryPageView(ctx context.Context, org, id string, layout cowork.Layout, sort *cowork.SortKey) ([]document.CoworkPage, error)
	OrgCreateFolder(ctx context.Context, org, parent, after string) (document.CoworkPage, error)
	OrgSearchPages(ctx context.Context, org, under, query string) ([]document.CoworkPage, error)
	OrgTemplates(ctx context.Context, org string) ([]document.CoworkPage, error)
	OrgSaveTemplate(ctx context.Context, org, id string) (document.CoworkPage, error)
	OrgStartTemplate(ctx context.Context, org, template, parent, after string) (document.CoworkPage, error)
}

// CoworkMenus keeps how the menu of the person's own Cowork stands.
type CoworkMenus interface {
	Menu(ctx context.Context) (document.CoworkMenu, error)
	ChangeMenu(ctx context.Context, patch document.CoworkMenuPatch) (document.CoworkMenu, error)
}

// CoworkPageService is what the page's CoworkPort calls: the pages of
// the person's own space, whose ID is empty, or of an organization.
type CoworkPageService struct {
	keyringAsker
	// opening makes the person's unlock and the watch open the Cowork
	// once.
	opening sync.Mutex
	own     PageStore
	orgs    OrgPages
	menus   CoworkMenus
	marks   ItemMarks
	// changes tells the page of a write to the person's own space.
	changes *CoworkService
	// unlocked runs what a locked Cowork put off, nil where nothing was.
	unlocked func(context.Context) error
	restored func(context.Context) error
}

// NewCoworkPageService returns the service over both spaces' pages.
func NewCoworkPageService(
	own PageStore, orgs OrgPages, changes *CoworkService, menus CoworkMenus, marks ItemMarks,
) *CoworkPageService {
	return &CoworkPageService{own: own, orgs: orgs, changes: changes, menus: menus, marks: marks}
}

// WithUnlocked has s run then once the person's Cowork is unlocked. It
// is a function rather than a method so the page's bindings do not
// carry it.
func WithUnlocked(s *CoworkPageService, then func(context.Context) error) *CoworkPageService {
	s.unlocked = then
	return s
}

// WithRestored returns s calling then after a page of the person's own
// trash is brought back.
func WithRestored(s *CoworkPageService, then func(context.Context) error) *CoworkPageService {
	s.restored = then
	return s
}

// CoworkNotices are what the person is told of their own Cowork: the
// code of why it takes no writing, and which files are damaged.
type CoworkNotices struct {
	Locked  string `json:"locked"`
	Damaged string `json:"damaged"`
}

// Notices answers what is wrong with the personal Cowork.
func (s *CoworkPageService) Notices() CoworkNotices {
	code, _, _ := errorx.CodeOf(s.own.Locked())
	out := CoworkNotices{Locked: code}
	if err := s.own.Damaged(); err != nil {
		out.Damaged = err.Error()
	}
	return out
}

// Unlock has the person unlock the keyring, asks the keychain for the
// key of their locked Cowork again, and where it answers opens what is
// on the disk.
func (s *CoworkPageService) Unlock(ctx context.Context) error {
	// A keyring left locked is said by the Cowork, as locked.
	_ = s.askKeyring(ctx)
	return s.open(ctx)
}

// open opens a locked Cowork, without asking the person.
func (s *CoworkPageService) open(ctx context.Context) error {
	s.opening.Lock()
	defer s.opening.Unlock()
	if s.own.Locked() == nil {
		return nil
	}
	if err := s.own.Unlock(ctx); err != nil {
		return err
	}
	if s.unlocked != nil {
		if err := s.unlocked(ctx); err != nil {
			slog.ErrorContext(ctx, "what waited for the Cowork to be unlocked failed", "error", err)
		}
	}
	s.changes.changed("", nil)
	return nil
}

// written writes a page of the person's own space and tells the page. No
// bot is woken by it (ADR-0377).
func (s *CoworkPageService) written(write func() (document.CoworkPage, error)) (document.CoworkPage, error) {
	p, err := write()
	if err == nil {
		s.changes.changed(p.ID, nil)
	}
	return p, err
}

// Pages answers every page of space outside the trash, or those in it,
// without their bodies.
func (s *CoworkPageService) Pages(ctx context.Context, space string, trashed bool) (document.CoworkPageList, error) {
	if space == "" {
		pages, err := s.own.Pages(ctx, trashed)
		return document.CoworkPageList{Pages: pages, Folders: true}, err
	}
	return s.orgs.OrgPages(ctx, space, trashed)
}

// Children answers the pages under parent alone, in their order,
// without their bodies.
func (s *CoworkPageService) Children(ctx context.Context, space, parent string) ([]document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgPageChildren(ctx, space, parent)
	}
	pages, err := s.own.Pages(ctx, false)
	return slices.DeleteFunc(pages, func(p document.CoworkPage) bool { return p.Parent != parent }), err
}

// Search answers the pages below under whose name or body holds query,
// the latest change first, without their bodies.
func (s *CoworkPageService) Search(ctx context.Context, space, under, query string) ([]document.CoworkPage, error) {
	if space == "" {
		return s.own.SearchPages(ctx, under, query)
	}
	return s.orgs.OrgSearchPages(ctx, space, under, query)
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
	return s.written(func() (document.CoworkPage, error) {
		return s.own.CreatePage(ctx, participant.OwnerID, parent, after)
	})
}

// Templates answers the templates of space the person may read, without
// their bodies.
func (s *CoworkPageService) Templates(ctx context.Context, space string) ([]document.CoworkPage, error) {
	if space == "" {
		return s.own.Templates(ctx)
	}
	return s.orgs.OrgTemplates(ctx, space)
}

// SaveTemplate makes a template of a page of space.
func (s *CoworkPageService) SaveTemplate(ctx context.Context, space, id string) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgSaveTemplate(ctx, space, id)
	}
	return s.written(func() (document.CoworkPage, error) {
		made, err := s.own.SaveTemplate(ctx, participant.OwnerID, id)
		return s.madeFrom(ctx, id, made, err)
	})
}

// StartTemplate makes a page of space from a template, under parent
// after the sibling after.
func (s *CoworkPageService) StartTemplate(ctx context.Context, space, template, parent, after string) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgStartTemplate(ctx, space, template, parent, after)
	}
	return s.written(func() (document.CoworkPage, error) {
		made, err := s.own.StartTemplate(ctx, participant.OwnerID, template, parent, after)
		return s.madeFrom(ctx, template, made, err)
	})
}

// madeFrom gives the page made the marks of src, which its words came
// from.
func (s *CoworkPageService) madeFrom(
	ctx context.Context, src string, made document.CoworkPage, err error,
) (document.CoworkPage, error) {
	if err != nil {
		return made, err
	}
	marks, err := s.marks.ItemsMarked(ctx, []string{src})
	if err == nil && marks != 0 {
		err = s.marks.MarkItems(ctx, []string{made.ID}, marks)
	}
	return made, err
}

// CreateFolder makes a blank folder under parent, the top where empty,
// after the sibling after.
func (s *CoworkPageService) CreateFolder(ctx context.Context, space, parent, after string) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgCreateFolder(ctx, space, parent, after)
	}
	return s.written(func() (document.CoworkPage, error) {
		return s.own.CreateFolder(ctx, participant.OwnerID, parent, after)
	})
}

// Change writes a page's title, body or both over the version named.
func (s *CoworkPageService) Change(ctx context.Context, space, id string, edit document.CoworkPageEdit) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgChangePage(ctx, space, id, edit)
	}
	return s.written(func() (document.CoworkPage, error) {
		return s.own.ChangePage(ctx, participant.OwnerID, id, edit)
	})
}

// SetValues sets and clears a page's values.
func (s *CoworkPageService) SetValues(ctx context.Context, space, id string, values map[string]json.RawMessage) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgSetPageValues(ctx, space, id, values)
	}
	return s.written(func() (document.CoworkPage, error) {
		return s.own.SetPageValues(ctx, participant.OwnerID, id, values)
	})
}

// SetSheet replaces what a page says of its children, over version.
func (s *CoworkPageService) SetSheet(ctx context.Context, space, id string, sheet cowork.Sheet, version int) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgSetPageSheet(ctx, space, id, sheet, version)
	}
	return s.written(func() (document.CoworkPage, error) {
		return s.own.SetPageSheet(ctx, participant.OwnerID, id, sheet, version)
	})
}

// Move puts a page under parent after the sibling after. confirmed is
// the stamp of the change of access the person agreed to (PreviewMove).
func (s *CoworkPageService) Move(ctx context.Context, space, id, parent, after, confirmed string) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgMovePage(ctx, space, id, parent, after, confirmed)
	}
	return s.written(func() (document.CoworkPage, error) {
		return s.own.MovePage(ctx, participant.OwnerID, id, parent, after)
	})
}

// PreviewMove says what a move would change of who may reach the page.
// Nobody but its owner reaches the person's own, which changes nothing.
func (s *CoworkPageService) PreviewMove(ctx context.Context, space, id, parent, after string) (document.CoworkMoveEffect, error) {
	if space != "" {
		return s.orgs.OrgPreviewMove(ctx, space, id, parent, after)
	}
	return document.CoworkMoveEffect{}, nil
}

// Menu is how the person's menu of a space stands.
func (s *CoworkPageService) Menu(ctx context.Context, space string) (document.CoworkMenu, error) {
	if space != "" {
		return s.orgs.OrgMenu(ctx, space)
	}
	return s.menus.Menu(ctx)
}

// ChangeMenu applies patch to that menu and answers it as it then
// stands.
func (s *CoworkPageService) ChangeMenu(ctx context.Context, space string, patch document.CoworkMenuPatch) (document.CoworkMenu, error) {
	if space != "" {
		return s.orgs.OrgChangeMenu(ctx, space, patch)
	}
	return s.menus.ChangeMenu(ctx, patch)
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
	if err == nil && s.restored != nil {
		// A page brought back gets its task now (ADR-0475 decision 20).
		if merr := s.restored(ctx); merr != nil {
			slog.ErrorContext(ctx, "the task of a restored page was not made", "error", merr)
		}
	}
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
	return s.written(func() (document.CoworkPage, error) {
		return s.own.RevertPage(ctx, participant.OwnerID, id, version, under)
	})
}

// TakeBack takes back what who changed since the version since.
func (s *CoworkPageService) TakeBack(ctx context.Context, space, id, who string, since int) (document.CoworkPage, error) {
	if space != "" {
		return s.orgs.OrgTakeBackPage(ctx, space, id, who, since)
	}
	return s.written(func() (document.CoworkPage, error) {
		return s.own.TakeBackPage(ctx, participant.OwnerID, id, who, since)
	})
}

// QueryView answers a page's children as its view of layout has them,
// in the order of sort where one is given.
func (s *CoworkPageService) QueryView(ctx context.Context, space, id string, layout cowork.Layout, sort *cowork.SortKey) ([]document.CoworkPage, error) {
	if space == "" {
		return s.own.QueryPageView(ctx, id, layout, sort)
	}
	return s.orgs.OrgQueryPageView(ctx, space, id, layout, sort)
}
