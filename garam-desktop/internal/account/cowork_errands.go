package account

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's task given to a bot of the person's own (ADR-0398).

// OrgAnswerErrand keeps the person's answer to what their bot asked on
// an errand, and answers the task.
func (c *Client) OrgAnswerErrand(ctx context.Context, errand, question string, d document.ErrandAnswerDraft) (document.Task, error) {
	id, err := uuid.Parse(errand)
	if err != nil {
		return document.Task{}, errorx.Wrap(err, "read the errand's id", errorx.KindInvalidArgument)
	}
	body := platformsdk.ErrandAnswerDraft{Button: d.Button, Words: optionalText(d.Words)}
	if d.Press != "" {
		press := platformsdk.CoworkErrandPress(d.Press)
		body.Press = &press
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Task{}, err
	}
	resp, err := api.AnswerErrandQuestionWithResponse(ctx, id, question, body)
	if err != nil {
		return document.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgRestartErrand has the bot start again on a stopped errand. run is
// the number of the run that stopped.
func (c *Client) OrgRestartErrand(ctx context.Context, errand string, run int) (document.Task, error) {
	id, err := uuid.Parse(errand)
	if err != nil {
		return document.Task{}, errorx.Wrap(err, "read the errand's id", errorx.KindInvalidArgument)
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Task{}, err
	}
	resp, err := api.RestartMyErrandWithResponse(ctx, id, platformsdk.ErrandRestart{Run: run})
	if err != nil {
		return document.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// ErrandBots answers the person's personal bots, the ones a task can be
// given to, oldest first.
func (c *Client) ErrandBots(ctx context.Context) ([]document.ErrandBot, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListPersonalBotsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	bots := make([]document.ErrandBot, 0, len(resp.JSON200.Bots))
	for _, b := range resp.JSON200.Bots {
		bot := document.ErrandBot{GRN: b.Grn, Name: b.Name, Off: b.SwitchedOffAt != nil}
		if b.Status != nil {
			bot.Status = string(*b.Status)
		}
		if b.PcName != nil {
			bot.PC = *b.PcName
		}
		if b.Pc != nil {
			bot.PCID = *b.Pc
		}
		if b.Look != nil {
			look := document.BotLook(lookOf(b.Look))
			bot.Look = &look
		}
		bots = append(bots, bot)
	}
	return bots, nil
}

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

// optionalText is nil for a field the request leaves out.
func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
