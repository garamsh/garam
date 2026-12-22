package account

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// OrgChat is one of the signed-in person's conversations in an
// organization.
type OrgChat struct {
	Org string `json:"org"`
	// With is the GRN of the other member or bot, or of the group.
	With  string `json:"with"`
	Group bool   `json:"group"`
	// LastID is empty, and LastAt zero, where nothing was said.
	LastID     string    `json:"lastId,omitempty"`
	LastBody   string    `json:"lastBody,omitempty"`
	LastSender string    `json:"lastSender,omitempty"`
	LastAt     time.Time `json:"lastAt"`
	Unread     int       `json:"unread"`
	// Teams are the teams the other one is in there, by name, at most
	// three of those the person may read, and MoreTeams how many more.
	Teams     []string `json:"teams,omitempty"`
	MoreTeams int      `json:"moreTeams,omitempty"`
}

// OrgChats is the person's conversations in every organization, and how
// reading each went.
type OrgChats struct {
	Chats []OrgChat          `json:"chats"`
	Orgs  []document.OrgRead `json:"orgs,omitempty"`
}

// orgReads is how each organization of an answer went.
func orgReads(reads *platformsdk.OrgReads) []document.OrgRead {
	if reads == nil {
		return nil
	}
	out := make([]document.OrgRead, 0, len(*reads))
	for _, r := range *reads {
		out = append(out, document.OrgRead{Org: r.Org, Name: r.Name, State: string(r.State)})
	}
	return out
}

func orgChat(org, with string, group bool, unread int, last *platformsdk.ChatMessage) OrgChat {
	out := OrgChat{Org: org, With: with, Group: group, Unread: unread}
	if last != nil {
		out.LastID, out.LastBody, out.LastSender, out.LastAt = last.Id, last.Body, last.Sender, last.SentAt
	}
	return out
}

// MyOrgChats reads the person's conversations in every organization. A
// garam that does not serve that list answers 404, and each of orgs is
// then read by itself, without their teams.
func (c *Client) MyOrgChats(ctx context.Context, orgs []string) (OrgChats, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return OrgChats{}, err
	}
	out := OrgChats{Chats: []OrgChat{}}
	params := &platformsdk.ListMyChatsParams{}
	for {
		resp, err := api.ListMyChatsWithResponse(ctx, params)
		if err != nil {
			return OrgChats{}, errorx.Wrap(err, "read the chats", errorx.KindUnavailable)
		}
		if resp.StatusCode() == http.StatusNotFound {
			return c.chatsOfEach(ctx, api, orgs)
		}
		if resp.JSON200 == nil {
			return OrgChats{}, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Conversations {
			chat := orgChat(one.Org, one.With, one.Group, one.Unread, one.Last)
			for _, team := range one.Teams {
				chat.Teams = append(chat.Teams, team.Name)
			}
			chat.MoreTeams = one.MoreTeams
			out.Chats = append(out.Chats, chat)
		}
		out.Orgs = worstReads(out.Orgs, orgReads(resp.JSON200.Orgs))
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// chatsOfEach reads the conversations of each organization by itself.
// One that cannot be read keeps nothing of the others back, and an error
// is answered only where every one failed.
func (c *Client) chatsOfEach(
	ctx context.Context, api *platformsdk.ClientWithResponses, orgs []string,
) (OrgChats, error) {
	out := OrgChats{Chats: []OrgChat{}}
	var failed []error
	for _, org := range orgs {
		chats, err := orgChatsOf(ctx, api, org)
		state := orgRead
		if err != nil {
			failed, state = append(failed, err), "unavailable"
		}
		out.Chats = append(out.Chats, chats...)
		out.Orgs = append(out.Orgs, document.OrgRead{Org: org, State: state})
	}
	if len(orgs) > 0 && len(failed) == len(orgs) {
		return OrgChats{}, errors.Join(failed...)
	}
	return out, nil
}

func orgChatsOf(ctx context.Context, api *platformsdk.ClientWithResponses, org string) ([]OrgChat, error) {
	var out []OrgChat
	params := &platformsdk.ListChatsParams{}
	for {
		resp, err := api.ListChatsWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "read the chats", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			// Somebody who may not read the chats there has none.
			if resp.StatusCode() == http.StatusForbidden {
				return nil, nil
			}
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Conversations {
			out = append(out, orgChat(org, one.With, one.Group, one.Unread, one.Last))
		}
		if resp.JSON200.NextPageToken == nil {
			return out, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

// ReadChat marks the person's conversation with the member or bot with
// in org read up to the message upTo.
func (c *Client) ReadChat(ctx context.Context, org, with, upTo string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.ReadChatWithResponse(ctx, org, &platformsdk.ReadChatParams{With: with, UpTo: upTo})
	if err != nil {
		return errorx.Wrap(err, "mark the chat read", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
