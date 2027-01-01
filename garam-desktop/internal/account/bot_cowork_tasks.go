package account

import (
	"context"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// What a page of the Cowork holds of questions, and what an errand asks
// in the words of one.

// movesRead is how many of a task's latest moves are read.
const movesRead = 50

// orgPerson is a member or a bot of the organization the task is in.
func orgPerson(p platformsdk.CoworkTaskPerson) tasktool.Person {
	return tasktool.Person{ID: p.Id, Name: p.Name, Bot: p.Bot, Standing: tasktool.StandingInOrg}
}

// text is what an optional field holds, empty where absent.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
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
