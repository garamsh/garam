package account

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's tasks by garam's task operations (ADR-0475 decision
// 21), read and moved as the signed-in person. None of these falls back
// to the old Cowork operations, so an organization whose tasks are not
// moved answers these 503 cowork.tasks_moving, as one being moved does.

// listPages is how many pages of the person's tasks are read, of
// tasksListed each.
const listPages = 10

// tasksMoving is the code garam refuses an organization's paths with
// while its tasks are not moved.
const tasksMoving = "cowork.tasks_moving"

// orgUnavailable and orgMoving are states of an organization a list
// could not read.
const (
	orgUnavailable = "unavailable"
	orgMoving      = "moving"
)

// questionPages and movePages are how many pages of a task's questions
// and of its moves are read.
const (
	questionPages = 10
	movePages     = 10
)

// OrgWorkList reads the open or the done tasks that name the person in
// every organization, or in only where it is given.
func (c *Client) OrgWorkList(ctx context.Context, only string, done bool) (worktask.List, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.List{}, err
	}
	me, err := c.session.Person()
	if err != nil {
		return worktask.List{}, err
	}
	size := platformsdk.PageSize(tasksListed)
	params := &platformsdk.ListMyTasksParams{PageSize: &size}
	if only != "" {
		params.OnlyOrg = &only
	}
	if done {
		params.Done = &done
	}
	out := worktask.List{Tasks: []worktask.Task{}, Orgs: []worktask.OrgRead{}}
	for range listPages {
		resp, err := api.ListMyTasksWithResponse(ctx, params)
		if err != nil {
			return worktask.List{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		if resp.StatusCode() == http.StatusServiceUnavailable && len(out.Orgs) == 0 {
			if reads := movingOrgs(ctx, api, only); reads != nil {
				out.Orgs = reads
				return out, nil
			}
		}
		page, err := taskAnswer[worktask.List](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return worktask.List{}, err
		}
		for _, one := range page.Tasks {
			one.Mine = me != "" && one.Assignee.ID == me
			out.Tasks = append(out.Tasks, one)
		}
		out.Orgs = worseReads(out.Orgs, page.Orgs)
		out.More = resp.JSON200.NextPageToken != nil
		if !out.More {
			break
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	markMoving(ctx, api, out.Orgs)
	return out, nil
}

// worseReads is was with what now says of each organization, one that
// was not read staying so.
func worseReads(was, now []worktask.OrgRead) []worktask.OrgRead {
	for _, one := range now {
		i := slices.IndexFunc(was, func(o worktask.OrgRead) bool { return o.Org == one.Org })
		switch {
		case i < 0:
			was = append(was, one)
		case one.State != orgRead:
			was[i] = one
		}
	}
	return was
}

// markMoving tells the organizations being moved from the others a list
// of the person's could not read. Such a list says `unavailable` of
// both, so each one's own path is asked, for a task no one has.
func markMoving(ctx context.Context, api *platformsdk.ClientWithResponses, reads []worktask.OrgRead) {
	for i := range reads {
		if reads[i].State != orgUnavailable {
			continue
		}
		resp, err := api.ListTasksWithResponse(ctx, reads[i].Org,
			&platformsdk.ListTasksParams{Id: &[]string{uuid.NewString()}})
		if err != nil || resp.StatusCode() != http.StatusServiceUnavailable {
			continue
		}
		var said platformsdk.Error
		if json.Unmarshal(resp.Body, &said) != nil || said.Reason == nil || *said.Reason != tasksMoving {
			continue
		}
		reads[i].State = orgMoving
		reads[i].RetryAfter, _ = strconv.Atoi(resp.HTTPResponse.Header.Get("Retry-After"))
	}
}

// movingOrgs reads again a 503 of a list of every organization. A list
// that read none answers that and names none, so each of the person's
// is asked for itself; the answer is nil where none is being moved.
func movingOrgs(ctx context.Context, api *platformsdk.ClientWithResponses, only string) []worktask.OrgRead {
	orgs, err := listOrgs(ctx, api)
	if err != nil {
		return nil
	}
	var reads []worktask.OrgRead
	for _, o := range orgs {
		if only == "" || only == o.ID {
			reads = append(reads, worktask.OrgRead{Org: o.ID, Name: o.Name, State: orgUnavailable})
		}
	}
	markMoving(ctx, api, reads)
	if !slices.ContainsFunc(reads, func(r worktask.OrgRead) bool { return r.State == orgMoving }) {
		return nil
	}
	return reads
}

// OrgWorkTask reads an organization's task with what happened to it.
// The task is read before that, so a move made between the two leaves
// the page an over that is refused.
func (c *Client) OrgWorkTask(ctx context.Context, org, id string) (worktask.Detail, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Detail{}, err
	}
	got, err := api.GetTaskWithResponse(ctx, org, id)
	if err != nil {
		return worktask.Detail{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	t, err := taskAnswer[worktask.Task](nil, got.HTTPResponse, got.Body, got.JSON200, got.JSON200 != nil)
	if err != nil {
		return worktask.Detail{}, err
	}
	out := worktask.Detail{
		Task: t, Previews: []worktask.LinkPreview{}, Moves: []worktask.Move{},
		Questions: []worktask.Question{}, Comments: []worktask.Comment{},
	}

	size := platformsdk.PageSize(movesRead)
	listing := &platformsdk.ListTaskMovesParams{PageSize: &size}
	for range movePages {
		resp, err := api.ListTaskMovesWithResponse(ctx, org, id, listing)
		if err != nil {
			return worktask.Detail{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		page, err := taskAnswer[worktask.Detail](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return worktask.Detail{}, err
		}
		out.Moves = append(out.Moves, page.Moves...)
		out.MoreMoves = resp.JSON200.NextPageToken != nil
		if !out.MoreMoves {
			break
		}
		listing.PageToken = resp.JSON200.NextPageToken
	}
	// garam answers the latest first.
	slices.Reverse(out.Moves)

	records := platformsdk.PageSize(recordsRead)
	asking := &platformsdk.ListTaskQuestionsParams{PageSize: &records}
	// The earliest asked come first, so the open one is often past the
	// first page.
	for range questionPages {
		resp, err := api.ListTaskQuestionsWithResponse(ctx, org, id, asking)
		if err != nil {
			return worktask.Detail{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		page, err := taskAnswer[worktask.Detail](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return worktask.Detail{}, err
		}
		out.Questions = append(out.Questions, page.Questions...)
		out.MoreQuestions = resp.JSON200.NextPageToken != nil
		if !out.MoreQuestions {
			break
		}
		asking.PageToken = resp.JSON200.NextPageToken
	}

	params := &platformsdk.ListTaskCommentsParams{PageSize: &records}
	for range commentPages {
		resp, err := api.ListTaskCommentsWithResponse(ctx, org, id, params)
		if err != nil {
			return worktask.Detail{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		page, err := taskAnswer[worktask.Detail](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return worktask.Detail{}, err
		}
		out.Comments = append(out.Comments, page.Comments...)
		out.MoreComments = resp.JSON200.NextPageToken != nil
		if !out.MoreComments {
			break
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
	out.Previews = orgPreviews(ctx, api, org, t.Links)
	return out, nil
}

// orgPreviews is what links lead to as the person may read it. Where
// the previews cannot be read, each link is answered without one.
func orgPreviews(
	ctx context.Context, api *platformsdk.ClientWithResponses, org string, links []string,
) []worktask.LinkPreview {
	out := []worktask.LinkPreview{}
	if len(links) == 0 {
		return out
	}
	resp, err := api.PreviewLinksWithResponse(ctx, org, platformsdk.LinkPreviewRequest{Links: links})
	if err == nil && resp.JSON200 != nil {
		var got []worktask.LinkPreview
		if convert(resp.JSON200.Previews, &got) == nil {
			return append(out, got...)
		}
	}
	for _, l := range links {
		out = append(out, worktask.LinkPreview{Link: l, State: "unavailable"})
	}
	return out
}

// workAsk is a question as the task operations take it.
func workAsk(a *worktask.Ask) (*platformsdk.TaskQuestionDraft, error) {
	if a == nil {
		return nil, nil
	}
	var out platformsdk.TaskQuestionDraft
	return &out, convert(a, &out)
}

// OrgWorkCreate makes a task in an organization.
func (c *Client) OrgWorkCreate(ctx context.Context, org string, d worktask.Draft) (worktask.Task, error) {
	id, err := uuid.Parse(d.ID)
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, "read the new task's ID", errorx.KindInvalidArgument)
	}
	ask, err := workAsk(d.Ask)
	if err != nil {
		return worktask.Task{}, err
	}
	body := platformsdk.TaskDraft{
		Id: id, Title: d.Title, Text: optionalText(d.Text), Assignee: optionalText(d.Assignee),
		Due: optionalText(d.Due), Ask: ask, Origin: optionalText(d.Origin),
		MadeIn: optionalText(d.MadeIn),
	}
	if len(d.Helpers) > 0 {
		body.Helpers = &d.Helpers
	}
	if len(d.Links) > 0 {
		body.Links = &d.Links
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.CreateTaskWithResponse(ctx, org, body)
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	t, err := taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON201, resp.JSON201 != nil)
	return titled(ctx, api, org, t), err
}

// linePages is how many pages of a page's task lines are read.
const linePages = 5

// OrgWorkPageLines reads the lines of the tasks made in a page, which
// whoever reads the page may see (ADR-0521).
func (c *Client) OrgWorkPageLines(ctx context.Context, org, page string) ([]worktask.PageLine, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	params := &platformsdk.ListPageTasksParams{Page: page}
	lines := []worktask.PageLine{}
	for range linePages {
		resp, err := api.ListPageTasksWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		read, err := taskAnswer[struct {
			Tasks         []worktask.PageLine `json:"tasks"`
			NextPageToken string              `json:"nextPageToken"`
		}](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return nil, err
		}
		lines = append(lines, read.Tasks...)
		if read.NextPageToken == "" {
			break
		}
		params.PageToken = &read.NextPageToken
	}
	return lines, nil
}

// OrgWorkMove makes one move on an organization's task.
func (c *Client) OrgWorkMove(ctx context.Context, org, id string, d worktask.MoveDraft) (worktask.Task, error) {
	ask, err := workAsk(d.Ask)
	if err != nil {
		return worktask.Task{}, err
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.MoveTaskWithResponse(ctx, org, id, platformsdk.TaskMoveDraft{
		Move: platformsdk.TaskMoveKind(d.Move), Over: d.Over,
		To: optionalText(d.To), Note: optionalText(d.Note), Ask: ask,
	})
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	t, err := taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
	return titled(ctx, api, org, t), err
}

// OrgWorkSetDue sets the day an organization's task is due, over the
// version of it the person read. An empty due takes it off.
func (c *Client) OrgWorkSetDue(ctx context.Context, org, id, due string, version int) (worktask.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.ChangeTaskWithResponse(ctx, org, id, platformsdk.TaskChange{Due: &due, Version: version})
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgWorkChange rewrites the title or the text of an organization's
// task, over the version of it the person read. A nil one stays.
func (c *Client) OrgWorkChange(
	ctx context.Context, org, id string, title, text *string, version int,
) (worktask.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.ChangeTaskWithResponse(ctx, org, id,
		platformsdk.TaskChange{Title: title, Text: text, Version: version})
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgWorkUnlink takes a link off an organization's task.
func (c *Client) OrgWorkUnlink(ctx context.Context, org, id, link string, version int) (worktask.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.UnlinkTaskWithResponse(ctx, org, id,
		&platformsdk.UnlinkTaskParams{Link: link, Version: version})
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgWorkEditComment changes a comment of the person's.
func (c *Client) OrgWorkEditComment(ctx context.Context, org, id, comment, body string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ChangeTaskCommentWithResponse(ctx, org, id, comment, platformsdk.TaskCommentChange{Body: body})
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusOK {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgWorkDeleteComment deletes a comment.
func (c *Client) OrgWorkDeleteComment(ctx context.Context, org, id, comment string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteTaskCommentWithResponse(ctx, org, id, comment)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgWorkAnswer answers a question of an organization's task.
func (c *Client) OrgWorkAnswer(
	ctx context.Context, org, id, question string, d worktask.AnswerDraft,
) (worktask.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.AnswerTaskQuestionWithResponse(ctx, org, id, question, platformsdk.TaskAnswerDraft{
		Button: d.Button, Words: optionalText(d.Words),
	})
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgWorkWithdraw takes back a question the person asked.
func (c *Client) OrgWorkWithdraw(ctx context.Context, org, id, question string) (worktask.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return worktask.Task{}, err
	}
	resp, err := api.WithdrawTaskQuestionWithResponse(ctx, org, id, question)
	if err != nil {
		return worktask.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[worktask.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgWorkComment writes the person's comment on an organization's task.
func (c *Client) OrgWorkComment(ctx context.Context, org, id, comment, body string) error {
	key, err := uuid.Parse(comment)
	if err != nil {
		return errorx.Wrap(err, "read the new comment's ID", errorx.KindInvalidArgument)
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.CommentTaskWithResponse(ctx, org, id, platformsdk.TaskCommentDraft{Id: key, Body: body})
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if code := resp.StatusCode(); code != http.StatusOK && code != http.StatusCreated {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// worstReads joins how the organizations went on two pages of a list:
// one that a page could not read stays unread.
func worstReads(was, now []document.OrgRead) []document.OrgRead {
	out := slices.Clone(was)
	for _, one := range now {
		i := slices.IndexFunc(out, func(o document.OrgRead) bool { return o.Org == one.Org })
		switch {
		case i < 0:
			out = append(out, one)
		case one.State != orgRead:
			out[i] = one
		}
	}
	return out
}

// orgRead is the state of an organization that was read.
const orgRead = "read"
