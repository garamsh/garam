package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/directmessage"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// The person's direct messages (ADR-0498). A message's words go to the
// API and the page and nowhere else: no error here carries them.

const unreachedMessages = "reach the organization's messages"

// codeUnsure is a send with no answer that says whether the message was
// kept.
const codeUnsure = "message.unsure"

// A 403 and a 400, whose reasons are the server's to add to.
const (
	codeForbidden = "message.forbidden"
	codeInvalid   = "message.invalid"
)

// noMessages says the server has no route for them, or has them off.
func noMessages(status int) bool {
	return status == http.StatusNotFound || status == http.StatusNotImplemented
}

// OrgRecipients lists whom the person may send a message whose name
// holds q, every organization's together. Signed out, or against a
// server without messages, it answers that none are offered.
func (c *Client) OrgRecipients(ctx context.Context, q string) (directmessage.Recipients, error) {
	none := directmessage.Recipients{Recipients: []directmessage.Recipient{}, Orgs: []worktask.OrgRead{}}
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if errorx.KindOf(err) == errorx.KindUnauthenticated {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	size := platformsdk.PageSize(tasksListed)
	params := &platformsdk.ListMyDirectMessageRecipientsParams{PageSize: &size, Q: optionalText(q)}
	out := none
	out.Offered = true
	for range listPages {
		resp, err := api.ListMyDirectMessageRecipientsWithResponse(ctx, params)
		if err != nil {
			return none, errorx.Wrap(err, unreachedMessages, errorx.KindUnavailable)
		}
		if noMessages(resp.StatusCode()) {
			return none, nil
		}
		page := resp.JSON200
		if page == nil {
			return none, refusedMessage(resp.HTTPResponse, resp.Body)
		}
		for _, r := range page.Recipients {
			one := directmessage.Recipient{
				Org: r.Org, OrgName: r.OrgName, ID: r.Id, Name: value(r.Name),
				Bot: r.Kind == platformsdk.DirectMessageRecipientBot, LastAt: r.LastAt,
			}
			if r.Teams != nil && len(*r.Teams) > 0 {
				one.Team = (*r.Teams)[0].Name
			}
			if err := convert(r.Look, &one.Look); err != nil {
				return none, err
			}
			out.Recipients = append(out.Recipients, one)
		}
		var orgs []worktask.OrgRead
		if err := convert(page.Orgs, &orgs); err != nil {
			return none, err
		}
		out.Orgs = worseReads(out.Orgs, orgs)
		out.Truncated = page.NextPageToken != nil
		if !out.Truncated {
			break
		}
		params.PageToken = page.NextPageToken
	}
	return out, nil
}

// OrgConversation reads a page of the messages with one person or bot,
// the latest where older is empty.
func (c *Client) OrgConversation(
	ctx context.Context, org, with, older string,
) (directmessage.Conversation, error) {
	var none directmessage.Conversation
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return none, err
	}
	params := &platformsdk.ListDirectMessagesParams{With: with, PageToken: optionalText(older)}
	resp, err := api.ListDirectMessagesWithResponse(ctx, org, params)
	if err != nil {
		return none, errorx.Wrap(err, unreachedMessages, errorx.KindUnavailable)
	}
	page := resp.JSON200
	if page == nil {
		return none, refusedMessage(resp.HTTPResponse, resp.Body)
	}
	out := directmessage.Conversation{
		Name: value(page.With.Name), Bot: page.With.Kind == platformsdk.DirectMessageWithBot,
		Deleted: page.With.Deleted, CanSend: page.CanSend,
		Messages: make([]directmessage.Message, 0, len(page.Messages)),
		Older:    value(page.NextPageToken),
	}
	if err := convert(page.With.Look, &out.Look); err != nil {
		return none, err
	}
	for _, m := range page.Messages {
		out.Messages = append(out.Messages, directmessage.Message{
			ID: m.Id, Mine: m.From != with && m.From != page.With.Id, Body: m.Body, At: m.CreatedAt,
			Outside: m.Outside,
		})
	}
	return out, nil
}

// OrgSendMessage sends d. One sent again under the same request ID is
// kept once, so a send with no answer may be made again.
func (c *Client) OrgSendMessage(ctx context.Context, d directmessage.Draft) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SendDirectMessageWithResponse(ctx, d.Org,
		platformsdk.DirectMessageDraft{RequestId: d.RequestID, To: d.To, Body: d.Body})
	if err != nil {
		return sendUnsure(err)
	}
	switch code := resp.StatusCode(); {
	case code == http.StatusCreated:
		return nil
	case code >= http.StatusInternalServerError && code != http.StatusNotImplemented:
		return sendUnsure(refusal(resp.HTTPResponse, resp.Body))
	}
	return refusedMessage(resp.HTTPResponse, resp.Body)
}

// refusedMessage is a refusal under a code the page has words for, where
// the server's own reason has none.
func refusedMessage(resp *http.Response, body []byte) error {
	err := refusedTask(resp, body)
	switch resp.StatusCode {
	case http.StatusForbidden:
		return errorx.WrapWithCode(err, codeForbidden, "the organization does not allow it", nil)
	case http.StatusBadRequest:
		return errorx.WrapWithCode(err, codeInvalid, "the organization did not take the message", nil)
	}
	return err
}

func sendUnsure(err error) error {
	return errorx.WrapWithCode(err, codeUnsure, "the message may have been sent", nil, errorx.KindUnavailable)
}

// value is what p holds, or nothing.
func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
