package account

import (
	"context"
	"slices"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An errand is work on a task kept on a Cowork page, so its run reads
// and moves that task through Cowork's routes (ADR-0475's order 11
// moves it to the task routes).

// movesRead is how many of a task's latest moves are read.
const movesRead = 50

// orgPerson is a member or a bot of the organization the task is in.
func orgPerson(p platformsdk.CoworkTaskPerson) tasktool.Person {
	return tasktool.Person{ID: p.Id, Name: p.Name, Bot: p.Bot, Standing: tasktool.StandingInOrg}
}

func orgOptional(p *platformsdk.CoworkTaskPerson) *tasktool.Person {
	if p == nil {
		return nil
	}
	out := orgPerson(*p)
	return &out
}

// text is what an optional field holds, empty where absent.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func orgMove(m platformsdk.CoworkTaskMove) tasktool.Move {
	return tasktool.Move{
		ID: m.Id, Move: string(m.Move), By: orgPerson(m.By), At: m.At, Status: string(m.Status),
		To: orgOptional(m.To), Note: text(m.Note), Question: text(m.Question),
	}
}

func orgTask(t platformsdk.CoworkTask) tasktool.Task {
	out := tasktool.Task{
		ID: t.Page, Title: t.Title, Status: string(t.Status), Stage: string(t.Stage),
		Assignee: orgPerson(t.Assignee), RequestedBy: orgPerson(t.RequestedBy),
		Accountable: orgOptional(t.Accountable), Next: orgOptional(t.Next),
		Last: orgMove(t.Last), OpenQuestions: t.Questions,
	}
	if t.Due != nil {
		out.Due = t.Due.Start
	}
	for _, m := range t.Moves {
		out.Moves = append(out.Moves, string(m))
	}
	return out
}

func orgQuestion(q platformsdk.CoworkQuestion) tasktool.Question {
	out := tasktool.Question{
		ID: q.Id, Text: q.Text, By: orgPerson(q.By), At: q.At, Yours: q.Yours, Withdrawn: q.WithdrawnAt != nil,
	}
	for _, b := range q.Buttons {
		out.Buttons = append(out.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: text(b.Note)})
	}
	if a := q.Answer; a != nil {
		out.Answer = &tasktool.Answer{Button: a.Button, Label: text(a.Label), Words: text(a.Words), By: orgPerson(a.By), At: a.At}
	}
	return out
}

// orgAsk is a question as the platform takes it.
func orgAsk(a *tasktool.Ask) *platformsdk.CoworkQuestionDraft {
	if a == nil {
		return nil
	}
	buttons := make([]platformsdk.CoworkButton, 0, len(a.Buttons))
	for _, b := range a.Buttons {
		buttons = append(buttons, platformsdk.CoworkButton{
			Label: b.Label, Kind: platformsdk.CoworkButtonKind(b.Kind), Note: optional(b.Note),
		})
	}
	return &platformsdk.CoworkQuestionDraft{Text: a.Text, Buttons: &buttons}
}

// optional is s as an optional field, absent where empty.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func taskQuestions(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string) ([]tasktool.Question, error) {
	resp, err := api.ListCoworkQuestionsWithResponse(ctx, org, id)
	if err != nil {
		return nil, errorx.Wrap(err, "read the page's questions", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]tasktool.Question, 0, len(resp.JSON200.Questions))
	for _, q := range resp.JSON200.Questions {
		out = append(out, orgQuestion(q))
	}
	return out, nil
}

// taskMoves reads the latest moves of a task, size of them, the latest
// first.
func taskMoves(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, size platformsdk.PageSize,
) (platformsdk.CoworkTaskMoveList, error) {
	resp, err := api.ListCoworkTaskMovesWithResponse(ctx, org, id, &platformsdk.ListCoworkTaskMovesParams{PageSize: &size})
	if err != nil {
		return platformsdk.CoworkTaskMoveList{}, errorx.Wrap(err, "read what happened to the task", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return platformsdk.CoworkTaskMoveList{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return *resp.JSON200, nil
}

func getTask(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string) (platformsdk.CoworkTask, error) {
	resp, err := api.GetCoworkTaskWithResponse(ctx, org, id)
	if err != nil {
		return platformsdk.CoworkTask{}, errorx.Wrap(err, "read the task", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return platformsdk.CoworkTask{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return *resp.JSON200, nil
}

// taskPage reads an errand's task, with the page it is kept on as its
// text.
func taskPage(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string,
) (tasktool.Detail, platformsdk.CoworkTask, error) {
	t, err := getTask(ctx, api, org, id)
	if err != nil {
		return tasktool.Detail{}, t, err
	}
	page, err := api.GetCoworkPageWithResponse(ctx, org, id)
	if err != nil {
		return tasktool.Detail{}, t, errorx.Wrap(err, "read the task's page", errorx.KindUnavailable)
	}
	if page.JSON200 == nil {
		return tasktool.Detail{}, t, taskRefusal(page.HTTPResponse, page.Body)
	}
	moves, err := taskMoves(ctx, api, org, id, movesRead)
	if err != nil {
		return tasktool.Detail{}, t, err
	}
	questions, err := taskQuestions(ctx, api, org, id)
	if err != nil {
		return tasktool.Detail{}, t, err
	}
	out := tasktool.Detail{
		Task: orgTask(t), Text: text(page.JSON200.Body), Questions: questions, More: moves.NextPageToken != nil,
	}
	for _, m := range moves.Moves {
		out.Moves = append(out.Moves, orgMove(m))
	}
	// The platform answers the latest first.
	slices.Reverse(out.Moves)
	return out, t, nil
}

func moveTask(
	ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, d tasktool.MoveDraft,
) (tasktool.Task, error) {
	resp, err := api.MoveCoworkTaskWithResponse(ctx, org, id, platformsdk.CoworkTaskMoveDraft{
		Move: platformsdk.CoworkTaskMoveKind(d.Move), Over: d.Over, To: optional(d.To), Note: optional(d.Note), Ask: orgAsk(d.Ask),
	})
	if err != nil {
		return tasktool.Task{}, lost(errorx.Wrap(err, "move the task", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return tasktool.Task{}, unwritten(resp.HTTPResponse, resp.Body)
	}
	return orgTask(*resp.JSON200), nil
}
