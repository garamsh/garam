package account

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's tasks over the platform (ADR-0377), read and moved
// as the signed-in person. Their shapes are the desktop's own task
// types, whose JSON is the API's.

// refusedTask reads a refused task call into an error that keeps the
// status and the code the API answered.
func refusedTask(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var e platformsdk.Error
	if json.Unmarshal(body, &e) == nil && e.Reason != nil {
		err = errorx.WrapWithCode(err, *e.Reason, "the organization's Cowork refused", nil)
	}
	return &document.Refused{Status: resp.StatusCode, Err: err}
}

// taskAnswer carries what a task call answered into T, or reads why
// there is no answer.
func taskAnswer[T any](err error, resp *http.Response, body []byte, got any, ok bool) (T, error) {
	var out T
	switch {
	case err != nil:
		return out, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	case !ok:
		return out, refusedTask(resp, body)
	}
	return out, convert(got, &out)
}

// OrgPageTasks reads the tasks the body of an organization's page draws
// a line for.
func (c *Client) OrgPageTasks(ctx context.Context, org, page string) ([]document.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListCoworkPageTasksWithResponse(ctx, org, page)
	if err != nil {
		return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	list, err := taskAnswer[struct {
		Tasks []document.Task `json:"tasks"`
	}](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
	return list.Tasks, err
}

// OrgTask reads the task at an organization's page.
func (c *Client) OrgTask(ctx context.Context, org, page string) (document.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Task{}, err
	}
	resp, err := api.GetCoworkTaskWithResponse(ctx, org, page)
	if err != nil {
		return document.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgQuestions reads every question of an organization's page.
func (c *Client) OrgQuestions(ctx context.Context, org, page string) ([]document.TaskQuestion, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListCoworkQuestionsWithResponse(ctx, org, page)
	if err != nil {
		return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	list, err := taskAnswer[struct {
		Questions []document.TaskQuestion `json:"questions"`
	}](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
	return list.Questions, err
}

// optionalText is nil for a field the request leaves out.
func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func questionDraft(d *document.TaskQuestionDraft) (*platformsdk.CoworkQuestionDraft, error) {
	if d == nil {
		return nil, nil
	}
	var out platformsdk.CoworkQuestionDraft
	return &out, convert(d, &out)
}

// OrgCreateTask makes a page of the organization's Cowork that is a
// task.
func (c *Client) OrgCreateTask(ctx context.Context, org string, d document.TaskDraft) (document.Task, error) {
	ask, err := questionDraft(d.Ask)
	if err != nil {
		return document.Task{}, err
	}
	body := platformsdk.CoworkTaskDraft{
		Title: d.Title, Body: optionalText(d.Body), Assignee: optionalText(d.Assignee),
		Parent: optionalText(d.Parent), Origin: optionalText(d.Origin), Ask: ask,
	}
	if d.Due != "" {
		day, err := time.Parse(time.DateOnly, d.Due)
		if err != nil {
			return document.Task{}, errorx.Wrap(err, "read the day the task is due", errorx.KindInvalidArgument)
		}
		body.Due = &openapi_types.Date{Time: day}
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Task{}, err
	}
	resp, err := api.CreateCoworkTaskWithResponse(ctx, org, body)
	if err != nil {
		return document.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON201, resp.JSON201 != nil)
}

// OrgMoveTask makes one move on the task at an organization's page.
func (c *Client) OrgMoveTask(ctx context.Context, org, page string, d document.TaskMoveDraft) (document.Task, error) {
	ask, err := questionDraft(d.Ask)
	if err != nil {
		return document.Task{}, err
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Task{}, err
	}
	resp, err := api.MoveCoworkTaskWithResponse(ctx, org, page, platformsdk.CoworkTaskMoveDraft{
		Move: platformsdk.CoworkTaskMoveKind(d.Move), Over: d.Over,
		To: optionalText(d.To), Note: optionalText(d.Note), Ask: ask,
	})
	if err != nil {
		return document.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgDeferTask puts an organization's task off for the person until
// until.
func (c *Client) OrgDeferTask(ctx context.Context, org, page string, until time.Time) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeferCoworkTaskWithResponse(ctx, org, page, platformsdk.CoworkTaskLater{Until: until})
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgResumeTask takes back the person's "later" on an organization's
// task.
func (c *Client) OrgResumeTask(ctx context.Context, org, page string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ResumeCoworkTaskWithResponse(ctx, org, page)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if status := resp.StatusCode(); status < http.StatusOK || status >= http.StatusMultipleChoices {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// OrgAnswer answers a question of an organization's task. A question
// that takes no answer any more is answered as it stands, in Settled.
func (c *Client) OrgAnswer(ctx context.Context, org, page, question string, d document.TaskAnswerDraft) (document.TaskAnswered, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.TaskAnswered{}, err
	}
	resp, err := api.AnswerCoworkQuestionWithResponse(ctx, org, page, question,
		platformsdk.CoworkAnswerDraft{Button: d.Button, Words: optionalText(d.Words)})
	if err != nil {
		return document.TaskAnswered{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if c := resp.ApplicationproblemJSON409; c != nil && c.Question != nil {
		var settled document.TaskQuestion
		if err := convert(c.Question, &settled); err != nil {
			return document.TaskAnswered{}, err
		}
		return document.TaskAnswered{Settled: &settled}, nil
	}
	task, err := taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
	if err != nil {
		return document.TaskAnswered{}, err
	}
	return document.TaskAnswered{Task: &task}, nil
}

// OrgWithdraw takes back a question of an organization's task.
func (c *Client) OrgWithdraw(ctx context.Context, org, page, question string) (document.Task, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Task{}, err
	}
	resp, err := api.WithdrawCoworkQuestionWithResponse(ctx, org, page, question)
	if err != nil {
		return document.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// MyOrgTasks reads the open tasks that name the person in every
// organization, or in only alone where it names one.
func (c *Client) MyOrgTasks(ctx context.Context, only string) (document.TaskList, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.TaskList{}, err
	}
	out := document.TaskList{}
	params := &platformsdk.ListMyCoworkTasksParams{OnlyOrg: optionalText(only)}
	for {
		resp, err := api.ListMyCoworkTasksWithResponse(ctx, params)
		if err != nil {
			return document.TaskList{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		page, err := taskAnswer[document.TaskList](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return document.TaskList{}, err
		}
		// The counts are of the whole list, so every page says them.
		out.Counts = page.Counts
		out.Orgs = worstReads(out.Orgs, page.Orgs)
		out.Tasks = append(out.Tasks, page.Tasks...)
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// MyOrgDoneTasks reads the done tasks that name the person in every
// organization, or in only alone, the latest done first.
func (c *Client) MyOrgDoneTasks(ctx context.Context, only string) (document.TaskList, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.TaskList{}, err
	}
	out := document.TaskList{}
	params := &platformsdk.ListMyDoneCoworkTasksParams{OnlyOrg: optionalText(only)}
	for {
		resp, err := api.ListMyDoneCoworkTasksWithResponse(ctx, params)
		if err != nil {
			return document.TaskList{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
		}
		page, err := taskAnswer[document.TaskList](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
		if err != nil {
			return document.TaskList{}, err
		}
		out.Tasks = append(out.Tasks, page.Tasks...)
		out.Orgs = worstReads(out.Orgs, page.Orgs)
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// MyOrgNotices reads the newest notices of every organization, or of
// only alone, one page of them.
func (c *Client) MyOrgNotices(ctx context.Context, only string) (document.TaskNoticeList, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.TaskNoticeList{}, err
	}
	resp, err := api.ListMyCoworkNoticesWithResponse(ctx, &platformsdk.ListMyCoworkNoticesParams{OnlyOrg: optionalText(only)})
	if err != nil {
		return document.TaskNoticeList{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.TaskNoticeList](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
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

// ReadOrgNotice marks one notice of an organization read.
func (c *Client) ReadOrgNotice(ctx context.Context, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ReadMyCoworkNoticesWithResponse(ctx, platformsdk.CoworkNoticesRead{Ids: &[]string{id}})
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
}
