package account

import (
	"context"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// BotRequest is a bot an organization asked a person to create: the
// name and the SOUL it starts from, which never change (#2794).
type BotRequest struct {
	ID string `json:"id"`
	// Organization is the organization's slug.
	Organization string `json:"organization"`
	Name         string `json:"name"`
	Soul         string `json:"soul"`
	// RequestedBy is the name of the administrator who asked.
	RequestedBy string `json:"requestedBy"`
	// State is asked, accepted, refused, withdrawn or lapsed.
	State string `json:"state"`
	// Bot is the GRN of the bot an acceptance created, empty before.
	Bot       string    `json:"bot"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// MyBotRequests lists the bots organizations asked the signed-in person
// to create.
func (c *Client) MyBotRequests(ctx context.Context) ([]BotRequest, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyBotCreationRequestsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the requests to create a bot", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	all := make([]BotRequest, 0, len(resp.JSON200.Requests))
	for _, r := range resp.JSON200.Requests {
		all = append(all, botRequest(r))
	}
	return all, nil
}

// AcceptBotRequest accepts the request: the platform creates the bot,
// which belongs to the organization.
func (c *Client) AcceptBotRequest(ctx context.Context, id string) (BotRequest, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return BotRequest{}, err
	}
	resp, err := api.AcceptBotCreationRequestWithResponse(ctx, id)
	if err != nil {
		return BotRequest{}, errorx.Wrap(err, "accept the request to create a bot", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return BotRequest{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return botRequest(*resp.JSON200), nil
}

// RefuseBotRequest refuses the request.
func (c *Client) RefuseBotRequest(ctx context.Context, id string) (BotRequest, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return BotRequest{}, err
	}
	resp, err := api.RefuseBotCreationRequestWithResponse(ctx, id)
	if err != nil {
		return BotRequest{}, errorx.Wrap(err, "refuse the request to create a bot", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return BotRequest{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return botRequest(*resp.JSON200), nil
}

func botRequest(r platformsdk.BotCreationRequest) BotRequest {
	q := BotRequest{
		ID: r.Id, Organization: r.Org, Name: r.Name, Soul: r.Soul,
		RequestedBy: r.RequestedBy.Name, State: string(r.State),
		CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
	}
	if r.Bot != nil {
		q.Bot = *r.Bot
	}
	return q
}
