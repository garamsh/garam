package account

import (
	"context"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// CheckOrgCoworkBotRead asks the organization whether a bot may be
// handed its page id to read (ADR-0319). bot is the slug of the bot's
// registration with org, or empty for the person's own personal bot
// acting for them. It answers the organization's allow as true and its
// deny as false; an organization that cannot be asked is an error, and
// the caller sends nothing on one.
func (c *Client) CheckOrgCoworkBotRead(ctx context.Context, org, id, bot string) (bool, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return false, err
	}
	var body platformsdk.CoworkBotReadCheckRequest
	if bot != "" {
		body.Bot = &bot
	}
	resp, err := api.CheckCoworkBotReadWithResponse(ctx, org, id, body)
	if err != nil {
		return false, errorx.Wrap(err, "check the bot's read", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return false, refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Decision == platformsdk.CoworkBotReadCheckAnswerDecisionAllow, nil
}
