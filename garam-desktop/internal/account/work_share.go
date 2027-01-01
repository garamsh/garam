package account

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// What the person does to an organization's task besides moving it: the
// pages it links, who of their bots does it, and its end.

// titled is t with the pages its answer says the assignee cannot read:
// those the person may share, under the titles they read them as.
func titled(
	ctx context.Context, api *platformsdk.ClientWithResponses, org string, t worktask.Task,
) worktask.Task {
	may := slices.DeleteFunc(t.Unshared, func(u worktask.Unshared) bool { return !u.MayShare })
	links := make([]string, len(may))
	for i, u := range may {
		links[i] = u.Link
	}
	for _, p := range orgPreviews(ctx, api, org, links) {
		if i := slices.IndexFunc(may, func(u worktask.Unshared) bool { return u.Link == p.Link }); i >= 0 {
			may[i].Title = p.Title
		}
	}
	t.Unshared = may
	return t
}

// OrgWorkDelete deletes an organization's task for good.
func (c *Client) OrgWorkDelete(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteTaskWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgWorkLink links a page to an organization's task, over the version
// of it the person read.
func (c *Client) OrgWorkLink(ctx context.Context, org, id, link string, version int) (worktask.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.LinkTaskWithResponse(ctx, org, id, platformsdk.TaskLinkDraft{Link: link, Version: version})
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	t, err := taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
	return titled(ctx, api, org, t), err
}

// OrgWorkGive has a bot of the person's do an organization's task.
// errand names the press, and over the move it was made on.
func (c *Client) OrgWorkGive(ctx context.Context, org, id, errand, bot, over string) (worktask.Task, error) {
	press, err := uuid.Parse(errand)
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, "read the press's ID", errorx.KindInvalidArgument)
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.GiveTaskToMyBotWithResponse(ctx, org, id, platformsdk.TaskErrandDraft{
		Id: press, Bot: bot, Over: over,
	})
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	t, err := taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
	return titled(ctx, api, org, t), err
}

// OrgWorkTakeBack takes an organization's task back from the person's
// bot, which ends its errand.
func (c *Client) OrgWorkTakeBack(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.TakeTaskFromMyBotWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgWorkShare lets the assignee of an organization's task edit one page
// it links (ADR-0475 decision 14). The share is Cowork's own, with the
// page alone, and the shares the page has stay as they are. One who
// reads the page by a share already keeps what that share reaches. assignee is the one the
// person was shown; a task that is another's by now shares nothing.
func (c *Client) OrgWorkShare(ctx context.Context, org, id, link, assignee string) error {
	page, err := grn.Parse(link)
	if err != nil || page.Service != "iam" || page.ServiceType != "document" || page.Organization != org {
		return errorx.NewWithCode(errorx.KindInvalidArgument, "task.links", "the link is no page of the organization", nil)
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	got, err := api.GetTaskWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	t, err := taskAnswer[worktask.Task](nil, got.HTTPResponse, got.Body, got.JSON200, got.JSON200 != nil)
	if err != nil {
		return err
	}
	if t.Assignee.ID != assignee {
		return errorx.NewWithCode(errorx.KindAborted, "task.assignee_changed",
			"the task's assignee has changed", nil)
	}
	now, err := c.OrgCoworkSharing(ctx, org, page.Identifier)
	if err != nil {
		return err
	}
	shares := make([]document.ShareDraft, 0, len(now.Shares)+1)
	mine := document.ShareDraft{Recipient: assignee, Role: document.RoleEdit, PageOnly: true}
	for _, s := range now.Shares {
		switch {
		case s.Recipient != mine.Recipient:
			shares = append(shares, document.ShareDraft{Recipient: s.Recipient, Role: s.Role, PageOnly: s.PageOnly})
		case s.Role == document.RoleEdit || s.Role == document.RoleManage:
			return nil
		default:
			// The share they have keeps what it reaches; its role alone rises.
			mine.PageOnly = s.PageOnly
		}
	}
	_, err = c.SetOrgCoworkShares(ctx, org, page.Identifier, append(shares, mine), nil)
	return err
}
