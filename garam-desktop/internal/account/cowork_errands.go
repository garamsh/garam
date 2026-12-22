package account

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's task given to a bot of the person's own (ADR-0398).

// OrgAssignErrand has a bot of the person's do the task at an
// organization's page, and answers the task.
func (c *Client) OrgAssignErrand(ctx context.Context, org, page string, d document.TaskErrandDraft) (document.Task, error) {
	id, err := uuid.Parse(d.ID)
	if err != nil {
		return document.Task{}, errorx.Wrap(err, "read the press's id", errorx.KindInvalidArgument)
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Task{}, err
	}
	resp, err := api.AssignTaskToMyBotWithResponse(ctx, org, page, platformsdk.CoworkErrandDraft{
		Id: id, Bot: d.Bot, Over: d.Over, Replaces: optionalText(d.Replaces),
	})
	if err != nil {
		return document.Task{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	return taskAnswer[document.Task](nil, resp.HTTPResponse, resp.Body, resp.JSON200, resp.JSON200 != nil)
}

// OrgReleaseErrand takes the task at an organization's page back from
// the person's bot.
func (c *Client) OrgReleaseErrand(ctx context.Context, org, page string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ReleaseTaskFromMyBotWithResponse(ctx, org, page)
	if err != nil {
		return errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusedTask(resp.HTTPResponse, resp.Body)
	}
	return nil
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
		bots = append(bots, bot)
	}
	return bots, nil
}
