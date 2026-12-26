package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's pages over the platform's page family (ADR-0363),
// read and written as the signed-in person.

const unreachable = "reach the organization's Cowork"

func orgPage(p platformsdk.CoworkPage, order int) (document.CoworkPage, error) {
	var out document.CoworkPage
	// Position is the platform's ordering text; the page is ordered by
	// where it stands among the pages beside it instead.
	if err := convert(p, &out); err != nil {
		return document.CoworkPage{}, err
	}
	if out.Properties == nil {
		out.Properties = map[string]json.RawMessage{}
	}
	out.Order = order
	out.Role = string(p.Access.Role)
	// The platform words a file's facts its own way.
	out.File = nil
	if p.File != nil {
		out.File = &document.CoworkPageFile{Type: p.File.MediaType, Size: int64(p.File.Bytes)}
	}
	return out, nil
}

// pageRefusal is refusal, a write that changes nothing told apart: the
// page is as the person wrote it, so the screens count it as saved.
func pageRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var said refused
	noChange, _, _ := errorx.CodeOf(document.ErrNoChange)
	if errors.As(err, &said) && said.code == noChange {
		return document.ErrNoChange
	}
	return err
}

// answeredPage turns a call that answered one page into it.
func answeredPage(err error, resp *http.Response, body []byte, p *platformsdk.CoworkPage) (document.CoworkPage, error) {
	if err != nil {
		return document.CoworkPage{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if p == nil {
		return document.CoworkPage{}, pageRefusal(resp, body)
	}
	out, err := orgPage(*p, 0)
	// A page answered whole has a body, an empty one where the server
	// leaves it out; in a list none means it was not asked for.
	if err == nil && out.Body == nil {
		out.Body = new(string)
	}
	return out, err
}

// orgPageList reads every page of one listing, and says whether the
// server sent word that it knows folders.
func (c *Client) orgPageList(ctx context.Context, org string, params platformsdk.ListCoworkPagesParams) (document.CoworkPageList, error) {
	out := document.CoworkPageList{Pages: []document.CoworkPage{}}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return out, err
	}
	for {
		resp, err := api.ListCoworkPagesWithResponse(ctx, org, &params)
		if err != nil {
			return out, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return out, refusal(resp.HTTPResponse, resp.Body)
		}
		out.Folders = out.Folders || knowsFolders(*resp.JSON200)
		for _, p := range resp.JSON200.Pages {
			if hidden(p) {
				continue
			}
			page, err := orgPage(p, len(out.Pages)+1)
			if err != nil {
				return out, err
			}
			out.Pages = append(out.Pages, page)
		}
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

func knowsFolders(l platformsdk.CoworkPageList) bool {
	// A server from before ADR-0439 says `drawers` alone.
	return l.Folders != nil && *l.Folders || l.Drawers != nil && *l.Drawers //nolint:staticcheck // the old name
}

// hidden says p is a reserved page the screens do not show: every one
// but the skills' page (ADR-0429), a value the app does not know too.
func hidden(p platformsdk.CoworkPage) bool {
	return p.Reserved != nil && *p.Reserved != platformsdk.CoworkPageReservedSkills
}

// treeBound is the most pages a server answers as one tree.
const treeBound = 2000

// orgPageTree reads the pages outside the trash as one tree. It answers
// false where the tree is not all of them: a server without the route,
// or one that reached its bound.
func (c *Client) orgPageTree(ctx context.Context, org string) (document.CoworkPageList, bool, error) {
	var out document.CoworkPageList
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return out, false, err
	}
	resp, err := api.GetCoworkPageTreeWithResponse(ctx, org, &platformsdk.GetCoworkPageTreeParams{})
	if err != nil {
		return out, false, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		if resp.StatusCode() == http.StatusNotFound {
			return out, false, nil
		}
		return out, false, refusal(resp.HTTPResponse, resp.Body)
	}
	if len(resp.JSON200.Pages) >= treeBound {
		return out, false, nil
	}
	out = document.CoworkPageList{Pages: []document.CoworkPage{}, Folders: knowsFolders(*resp.JSON200)}
	// What is under a hidden page is left out with it: a parent comes
	// before its children.
	reserved := map[string]bool{}
	for _, p := range resp.JSON200.Pages {
		if hidden(p) || p.Parent != nil && reserved[*p.Parent] {
			reserved[p.Id] = true
			continue
		}
		page, err := orgPage(p, len(out.Pages)+1)
		if err != nil {
			return out, false, err
		}
		out.Pages = append(out.Pages, page)
	}
	return out, true, nil
}

// OrgPages reads every page outside the trash and the bots' memory, or
// those in the trash. Where the server answers no whole tree they are
// read a level at a time.
func (c *Client) OrgPages(ctx context.Context, org string, trashed bool) (document.CoworkPageList, error) {
	if trashed {
		return c.orgPageList(ctx, org, platformsdk.ListCoworkPagesParams{Trashed: &trashed})
	}
	tree, whole, err := c.orgPageTree(ctx, org)
	if err != nil || whole {
		return tree, err
	}
	out, err := c.orgPageList(ctx, org, platformsdk.ListCoworkPagesParams{})
	if err != nil {
		return out, err
	}
	for i := 0; i < len(out.Pages); i++ {
		kids, err := c.OrgPageChildren(ctx, org, out.Pages[i].ID)
		if err != nil {
			return out, err
		}
		out.Pages = append(out.Pages, kids...)
	}
	return out, nil
}

// OrgPageChildren reads the pages under parent alone, in their order.
func (c *Client) OrgPageChildren(ctx context.Context, org, parent string) ([]document.CoworkPage, error) {
	list, err := c.orgPageList(ctx, org, platformsdk.ListCoworkPagesParams{Parent: optional(parent)})
	return list.Pages, err
}

// OrgSearchPages asks the server for the pages below under that hold
// query.
func (c *Client) OrgSearchPages(ctx context.Context, org, under, query string) ([]document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.SearchCoworkPagesWithResponse(ctx, org, &platformsdk.SearchCoworkPagesParams{Q: query, Under: &under})
	if err != nil {
		return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := []document.CoworkPage{}
	for _, p := range resp.JSON200.Pages {
		if hidden(p) {
			continue
		}
		page, err := orgPage(p, len(out)+1)
		if err != nil {
			return nil, err
		}
		out = append(out, page)
	}
	return out, nil
}

// OrgPage reads a page with its body.
func (c *Client) OrgPage(ctx context.Context, org, id string) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.GetCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON200)
}

// OrgTemplates reads every template the person may read, by title,
// without their bodies (ADR-0436).
func (c *Client) OrgTemplates(ctx context.Context, org string) ([]document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	out := []document.CoworkPage{}
	params := platformsdk.ListCoworkTemplatesParams{}
	for {
		resp, err := api.ListCoworkTemplatesWithResponse(ctx, org, &params)
		if err != nil {
			return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, pageRefusal(resp.HTTPResponse, resp.Body)
		}
		for _, p := range resp.JSON200.Pages {
			page, err := orgPage(p, len(out)+1)
			if err != nil {
				return nil, err
			}
			out = append(out, page)
		}
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// OrgSaveTemplate makes a template of the page id, the person's alone.
func (c *Client) OrgSaveTemplate(ctx context.Context, org, id string) (document.CoworkPage, error) {
	return c.orgDrafted(ctx, org, platformsdk.CoworkPageDraft{TemplateOf: &id})
}

// OrgStartTemplate makes a page from template under parent after the
// sibling after.
func (c *Client) OrgStartTemplate(ctx context.Context, org, template, parent, after string) (document.CoworkPage, error) {
	return c.orgDrafted(ctx, org, platformsdk.CoworkPageDraft{FromTemplate: &template, Parent: optional(parent), After: optional(after)})
}

func (c *Client) orgDrafted(ctx context.Context, org string, draft platformsdk.CoworkPageDraft) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.CreateCoworkPageWithResponse(ctx, org, draft)
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON201)
}

// OrgCreatePage makes a blank page under parent after the sibling after.
func (c *Client) OrgCreatePage(ctx context.Context, org, parent, after string) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.CreateCoworkPageWithResponse(ctx, org, platformsdk.CoworkPageDraft{Parent: optional(parent), After: optional(after)})
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON201)
}

// OrgCreateFolder makes a blank folder under parent, the top where
// empty, after the sibling after.
func (c *Client) OrgCreateFolder(ctx context.Context, org, parent, after string) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	// Both names, so that a server from before ADR-0439 makes a folder too.
	marked := true
	resp, err := api.CreateCoworkPageWithResponse(ctx, org, platformsdk.CoworkPageDraft{Folder: &marked, Drawer: &marked, Parent: optional(parent), After: optional(after)})
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON201)
}

// OrgChangePage writes a page's title, body or both over e.Version.
func (c *Client) OrgChangePage(ctx context.Context, org, id string, e document.CoworkPageEdit) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.ChangeCoworkPageWithResponse(ctx, org, id, platformsdk.CoworkPageChange{Title: e.Title, Body: e.Body, Version: e.Version})
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON200)
}

// OrgSetPageValues sets and clears values over the page's latest
// version.
func (c *Client) OrgSetPageValues(ctx context.Context, org, id string, values map[string]json.RawMessage) (document.CoworkPage, error) {
	cur, err := c.OrgPage(ctx, org, id)
	if err != nil {
		return document.CoworkPage{}, err
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	patch := map[string]any{}
	for key, v := range values {
		patch[key] = v
	}
	resp, err := api.SetCoworkPagePropertiesWithResponse(ctx, org, id, platformsdk.CoworkPropertyPatch{Properties: patch, Version: cur.Version})
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON200)
}

// OrgSetPageSheet replaces a page's sheet over version.
func (c *Client) OrgSetPageSheet(ctx context.Context, org, id string, sheet cowork.Sheet, version int) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	var wire platformsdk.CoworkSheet
	if err := convert(sheet, &wire); err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.ChangeCoworkPageSheetWithResponse(ctx, org, id, platformsdk.CoworkSheetChange{Sheet: wire, Version: version})
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON200)
}

// OrgMovePage puts a page under parent after the sibling after.
// confirmed is the stamp of the change of access the person agreed to,
// empty where they were asked nothing.
func (c *Client) OrgMovePage(ctx context.Context, org, id, parent, after, confirmed string) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.MoveCoworkPageWithResponse(ctx, org, id, platformsdk.CoworkPageMove{Parent: optional(parent), After: optional(after), Confirmed: optional(confirmed)})
	if err != nil {
		return answeredPage(err, nil, nil, nil)
	}
	return answeredPage(nil, resp.HTTPResponse, resp.Body, resp.JSON200)
}

// OrgTrashPage moves a page to the trash.
func (c *Client) OrgTrashPage(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.TrashCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgRestorePage brings a page back from the trash.
func (c *Client) OrgRestorePage(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RestoreCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgPageVersions reads a page's versions, the first first, each with
// its body, which the platform's list leaves out.
func (c *Client) OrgPageVersions(ctx context.Context, org, id string) ([]document.CoworkPageVersion, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	list, err := api.ListCoworkPageVersionsWithResponse(ctx, org, id)
	if err != nil {
		return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if list.JSON200 == nil {
		return nil, refusal(list.HTTPResponse, list.Body)
	}
	out := []document.CoworkPageVersion{}
	for _, v := range list.JSON200.Versions {
		full, err := api.GetCoworkPageVersionWithResponse(ctx, org, id, v.Version)
		if err != nil {
			return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		if full.JSON200 == nil {
			return nil, refusal(full.HTTPResponse, full.Body)
		}
		var version document.CoworkPageVersion
		if err := convert(*full.JSON200, &version); err != nil {
			return nil, err
		}
		out = append(out, version)
	}
	slices.SortFunc(out, func(a, b document.CoworkPageVersion) int { return a.Version - b.Version })
	return out, nil
}

// OrgNamePageVersion puts a name on a version.
func (c *Client) OrgNamePageVersion(ctx context.Context, org, id string, version int, name string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.NameCoworkPageVersionWithResponse(ctx, org, id, version, platformsdk.CoworkVersionName{Name: name})
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgRevertPage takes a page, and with under the pages below it, back to
// a version, and answers the page as it then stands.
func (c *Client) OrgRevertPage(ctx context.Context, org, id string, version int, under bool) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.RevertCoworkPageWithResponse(ctx, org, id, platformsdk.CoworkPageRevert{Version: &version, Under: &under})
	if err != nil {
		return document.CoworkPage{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.CoworkPage{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.OrgPage(ctx, org, id)
}

// OrgTakeBackPage takes back what who changed since the version since.
func (c *Client) OrgTakeBackPage(ctx context.Context, org, id, who string, since int) (document.CoworkPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkPage{}, err
	}
	resp, err := api.TakeBackCoworkPageChangesWithResponse(ctx, org, id, platformsdk.CoworkPageTakeBack{Principal: who, Since: since})
	if err != nil {
		return document.CoworkPage{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.CoworkPage{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.OrgPage(ctx, org, id)
}

// OrgQueryPageView answers a page's children as its view of layout
// filters and sorts them, or in the order of sort, and in their order
// where its sheet has no such view and no sort is given, or the view is
// a calendar, which asks for a span. A sort over a layout the sheet has
// no view of goes over its first view that is none.
func (c *Client) OrgQueryPageView(ctx context.Context, org, id string, layout cowork.Layout, sort *cowork.SortKey) ([]document.CoworkPage, error) {
	page, err := c.OrgPage(ctx, org, id)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(page.Sheet.Views, func(v cowork.View) bool { return v.Layout == layout })
	if i < 0 && sort != nil {
		i = slices.IndexFunc(page.Sheet.Views, func(v cowork.View) bool { return v.Layout != cowork.LayoutCalendar })
	}
	if i < 0 || layout == cowork.LayoutCalendar {
		return c.OrgPageChildren(ctx, org, id)
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	query := platformsdk.CoworkViewQuery{TimeZone: localZone()}
	if sort != nil {
		keys := []platformsdk.CoworkSortKey{{Property: string(sort.Property), Direction: platformsdk.CoworkSortDirection(sort.Direction)}}
		query.Sort = &keys
	}
	out := []document.CoworkPage{}
	for {
		resp, err := api.QueryCoworkViewWithResponse(ctx, org, id, page.Sheet.Views[i].ID, query)
		if err != nil {
			return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, p := range resp.JSON200.Pages {
			row, err := orgPage(p, len(out)+1)
			if err != nil {
				return nil, err
			}
			out = append(out, row)
		}
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		query.PageToken = resp.JSON200.NextPageToken
	}
}

// localZone is the IANA name of this PC's time zone, UTC where the
// system does not say.
func localZone() string {
	if name := time.Local.String(); name != "Local" {
		return name
	}
	return "UTC"
}
