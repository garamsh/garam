package account

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// idsRead is how many tasks garam takes the IDs of at once.
const idsRead = 100

// OrgWorkLinking reads the tasks that link a page of an organization and
// the person is in.
func (c *Client) OrgWorkLinking(ctx context.Context, org, page string) ([]worktask.Task, error) {
	link := "grn:" + org + "/iam/document/" + page
	return c.orgTasks(ctx, org, platformsdk.ListTasksParams{Link: &link})
}

// OrgWorkByIDs reads those of an organization's tasks the person is in.
func (c *Client) OrgWorkByIDs(ctx context.Context, org string, ids []string) ([]worktask.Task, error) {
	out := []worktask.Task{}
	for some := range slices.Chunk(ids, idsRead) {
		got, err := c.orgTasks(ctx, org, platformsdk.ListTasksParams{Id: &some})
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return out, nil
}

// orgTasks reads an organization's tasks as asked, to listPages pages.
func (c *Client) orgTasks(
	ctx context.Context, org string, params platformsdk.ListTasksParams,
) ([]worktask.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	me, err := c.session.Person()
	if err != nil {
		return nil, err
	}
	size := platformsdk.PageSize(tasksListed)
	params.PageSize = &size
	out := []worktask.Task{}
	for range listPages {
		resp, err := api.ListTasksWithResponse(ctx, org, &params)
		if err != nil {
			return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		page, err := taskAnswer[worktask.List](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return nil, err
		}
		for _, one := range page.Tasks {
			one.Mine = me != "" && one.Assignee.ID == me
			out = append(out, one)
		}
		if resp.JSON200.NextPageToken == nil {
			break
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	return out, nil
}
