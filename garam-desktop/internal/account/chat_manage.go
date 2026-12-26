package account

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// SetChat names or archives the person's chat with the bot with in org;
// a nil field stays.
func (c *Client) SetChat(ctx context.Context, org, with string, name *string, archived *bool) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SetChatSettingsWithResponse(ctx, org, &platformsdk.SetChatSettingsParams{With: with},
		platformsdk.ChatSettings{Name: name, Archived: archived})
	if err != nil {
		return errorx.Wrap(err, "keep the chat's settings", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Suggestions reports whether the person has the answers of the bot with
// in org come with a suggestion, as they do unless they turned it off.
func (c *Client) Suggestions(ctx context.Context, org, with string) (bool, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return false, err
	}
	resp, err := api.ListChatMessagesWithResponse(ctx, org, &platformsdk.ListChatMessagesParams{With: with})
	if err != nil {
		return false, errorx.Wrap(err, "read the chat's settings", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return false, refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Suggest == nil || *resp.JSON200.Suggest, nil
}

// SetSuggestions has the answers of the bot with in org come with a
// suggestion to the person, or not.
func (c *Client) SetSuggestions(ctx context.Context, org, with string, on bool) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SetChatSettingsWithResponse(ctx, org, &platformsdk.SetChatSettingsParams{With: with},
		platformsdk.ChatSettings{Suggest: &on})
	if err != nil {
		return errorx.Wrap(err, "keep the chat's settings", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// DeleteChat deletes the person's chat with the bot with in org. A chat
// the server says it has none of is deleted, so deleting again after an
// answer that was lost succeeds.
func (c *Client) DeleteChat(ctx context.Context, org, with string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteChatWithResponse(ctx, org, &platformsdk.DeleteChatParams{With: with})
	if err != nil {
		return errorx.Wrap(err, "delete the chat", errorx.KindUnavailable)
	}
	if resp.StatusCode() == http.StatusNoContent || noSuchChat(resp.StatusCode(), resp.Body) {
		return nil
	}
	return refusal(resp.HTTPResponse, resp.Body)
}

// noSuchChat says whether the server answered that it has no such chat,
// and not, as a server without the route does, a 404 that says nothing.
func noSuchChat(status int, body []byte) bool {
	var problem platformsdk.Error
	return status == http.StatusNotFound && json.Unmarshal(body, &problem) == nil &&
		problem.Detail != nil && *problem.Detail != ""
}
