package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// An organization's chat rooms are the platform's (ADR-0293): the
// signed-in account reads them and writes in them as the person, in
// the desktop's own room types, whose JSON is the API's.

// decoded reads what the platform answered into out, or why it did not.
func decoded[T any](resp *http.Response, body []byte, answered *T, out any) error {
	if answered == nil {
		return refusal(resp, body)
	}
	return convert(*answered, out)
}

// OrgCoworkRoom reads who is in a room of the organization and its
// meetings.
func (c *Client) OrgCoworkRoom(ctx context.Context, org, id string) (document.Room, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Room{}, err
	}
	resp, err := api.GetCoworkRoomWithResponse(ctx, org, id)
	if err != nil {
		return document.Room{}, errorx.Wrap(err, "read the chat room", errorx.KindUnavailable)
	}
	var out document.Room
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// SetOrgCoworkRoomMembers sets who is in a room of the organization.
func (c *Client) SetOrgCoworkRoomMembers(ctx context.Context, org, id string, members []string) (document.Room, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Room{}, err
	}
	resp, err := api.SetCoworkRoomMembersWithResponse(ctx, org, id, platformsdk.CoworkRoomMembers{Members: members})
	if err != nil {
		return document.Room{}, errorx.Wrap(err, "set who is in the chat room", errorx.KindUnavailable)
	}
	var out document.Room
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// OrgCoworkRoomMessages reads a page of a room of the organization:
// the latest, or the older page the platform's page token before names.
// The page's Next is the platform's next page token.
func (c *Client) OrgCoworkRoomMessages(ctx context.Context, org, id, before string) (document.RoomMessagePage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.RoomMessagePage{}, err
	}
	params := &platformsdk.ListCoworkRoomMessagesParams{}
	if before != "" {
		params.PageToken = &before
	}
	resp, err := api.ListCoworkRoomMessagesWithResponse(ctx, org, id, params)
	if err != nil {
		return document.RoomMessagePage{}, errorx.Wrap(err, "read the chat room", errorx.KindUnavailable)
	}
	var out document.RoomMessagePage
	if err := decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out); err != nil {
		return document.RoomMessagePage{}, err
	}
	if resp.JSON200.NextPageToken != nil {
		out.Next = *resp.JSON200.NextPageToken
	}
	return out, nil
}

// PostOrgCoworkRoomMessage says body in a room of the organization.
func (c *Client) PostOrgCoworkRoomMessage(ctx context.Context, org, id, body string) (document.RoomMessage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.RoomMessage{}, err
	}
	resp, err := api.PostCoworkRoomMessageWithResponse(ctx, org, id, platformsdk.CoworkRoomMessageDraft{Body: body})
	if err != nil {
		return document.RoomMessage{}, errorx.Wrap(err, "say it in the chat room", errorx.KindUnavailable)
	}
	var out document.RoomMessage
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON201, &out)
}

// StartOrgCoworkMeeting starts a meeting in a room of the organization.
func (c *Client) StartOrgCoworkMeeting(ctx context.Context, org, id string, d document.MeetingDraft) (document.Meeting, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Meeting{}, err
	}
	var draft platformsdk.CoworkMeetingDraft
	if err := convert(d, &draft); err != nil {
		return document.Meeting{}, err
	}
	resp, err := api.StartCoworkMeetingWithResponse(ctx, org, id, draft)
	if err != nil {
		return document.Meeting{}, errorx.Wrap(err, "start the meeting", errorx.KindUnavailable)
	}
	var out document.Meeting
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON201, &out)
}

// EndOrgCoworkMeeting ends a meeting of a room of the organization.
func (c *Client) EndOrgCoworkMeeting(ctx context.Context, org, room, meeting string) (document.Meeting, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Meeting{}, err
	}
	resp, err := api.EndCoworkMeetingWithResponse(ctx, org, room, meeting)
	if err != nil {
		return document.Meeting{}, errorx.Wrap(err, "end the meeting", errorx.KindUnavailable)
	}
	var out document.Meeting
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// AddOrgCoworkActionItem makes a to-do of a meeting of the
// organization.
func (c *Client) AddOrgCoworkActionItem(ctx context.Context, org, room, meeting string, a document.ActionItem) (document.Node, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Node{}, err
	}
	var item platformsdk.CoworkActionItem
	if err := convert(a, &item); err != nil {
		return document.Node{}, err
	}
	resp, err := api.AddCoworkMeetingTodoWithResponse(ctx, org, room, meeting, item)
	if err != nil {
		return document.Node{}, errorx.Wrap(err, "add the action item", errorx.KindUnavailable)
	}
	return answered(resp.HTTPResponse, resp.Body, resp.JSON201)
}
