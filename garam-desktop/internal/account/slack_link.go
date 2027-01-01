package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/lib/errorx"
)

// SlackLink is the signed-in person's own Slack account in the
// workspace an organization connected (ADR-0485 decision 3).
type SlackLink struct {
	// Connected is whether the organization connected a workspace.
	Connected bool `json:"connected"`
	// Linked is whether the person linked an account there, and Name
	// its name in Slack, empty where Slack gave none.
	Linked bool   `json:"linked"`
	Name   string `json:"name"`
	// Try is the person's last start of a link, for an hour after it
	// began, and nil after that.
	Try *SlackTry `json:"try"`
}

// SlackTry is one start of a link, made in a browser.
type SlackTry struct {
	// ID tells one start from another and opens nothing.
	ID string `json:"id"`
	// State is waiting, linked or failed, or one a later server adds.
	State string `json:"state"`
	// Reason is garam's code for why a failed one failed.
	Reason string `json:"reason"`
}

// SlackLink reads the person's own Slack account in org's workspace.
func (c *Client) SlackLink(ctx context.Context, org string) (SlackLink, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return SlackLink{}, err
	}
	resp, err := api.GetMySlackLinkWithResponse(ctx, org)
	if err != nil {
		return SlackLink{}, errorx.Wrap(err, "read the person's Slack account", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return SlackLink{}, refusal(resp.HTTPResponse, resp.Body)
	}
	link := SlackLink{Connected: resp.JSON200.Connected}
	if linked := resp.JSON200.Linked; linked != nil {
		link.Linked, link.Name = true, linked.Name
	}
	if try := resp.JSON200.LastTry; try != nil {
		link.Try = &SlackTry{ID: try.Id, State: string(try.State), Reason: text(try.Reason)}
	}
	return link, nil
}

// EndSlackLink ends the person's own link in org's workspace. One that
// is not there is ended already.
func (c *Client) EndSlackLink(ctx context.Context, org string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.EndSlackLinkWithResponse(ctx, org)
	if err != nil {
		return errorx.Wrap(err, "end the person's Slack link", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
