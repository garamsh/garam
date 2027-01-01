package account

import (
	"context"
	"net/http"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// The person's Inbox in garam (ADR-0475 decision 21).

// OrgInboxRows reads garam's rows of the person, the put away ones
// where done.
func (c *Client) OrgInboxRows(ctx context.Context, done bool) (inbox.List, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return inbox.List{}, err
	}
	size := platformsdk.PageSize(tasksListed)
	params := &platformsdk.ListMyInboxParams{PageSize: &size}
	if done {
		params.Done = &done
	}
	out := inbox.List{Rows: []inbox.Row{}, Orgs: []worktask.OrgRead{}}
	for range listPages {
		resp, err := api.ListMyInboxWithResponse(ctx, params)
		if err != nil {
			return inbox.List{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		if resp.StatusCode() == http.StatusServiceUnavailable && len(out.Orgs) == 0 {
			if reads := movingOrgs(ctx, api, ""); reads != nil {
				out.Orgs = reads
				return out, nil
			}
		}
		page, err := taskAnswer[inbox.List](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return inbox.List{}, err
		}
		// The counts are of the whole list on every page.
		out.Rows, out.Yours, out.Unread = append(out.Rows, page.Rows...), page.Yours, page.Unread
		out.Orgs = worseReads(out.Orgs, page.Orgs)
		for _, link := range page.More {
			if !slices.Contains(out.More, link) {
				out.More = append(out.More, link)
			}
		}
		if page.OutsideOrgs != "" && (out.OutsideOrgs == "" || page.OutsideOrgs != orgRead) {
			out.OutsideOrgs = page.OutsideOrgs
		}
		out.Truncated = resp.JSON200.NextPageToken != nil
		if !out.Truncated {
			break
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	markMoving(ctx, api, out.Orgs)
	return out, nil
}

// OrgMarkInbox sets the reader's marks on rows of garam's.
func (c *Client) OrgMarkInbox(ctx context.Context, m inbox.Marks) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.MarkMyInboxWithResponse(ctx, platformsdk.InboxMarks{
		Ids: m.IDs, Read: m.Read, Done: m.Done, Later: m.Later,
	})
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if code := resp.StatusCode(); code != http.StatusOK && code != http.StatusNoContent {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}
