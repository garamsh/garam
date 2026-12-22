package account

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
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

func orgChat(org, with string, group bool, unread int, last *platformsdk.ChatMessage) OrgChat {
	out := OrgChat{Org: org, With: with, Group: group, Unread: unread}
	if last != nil {
		out.LastID, out.LastBody, out.LastSender, out.LastAt = last.Id, last.Body, last.Sender, last.SentAt
	}
	return out
}

// orgChatsAtOnce is how many organizations are read at the same time,
// and orgChatsWait how long each may take, under what the screen waits
// for the whole list.
const (
	orgChatsAtOnce = 8
	orgChatsWait   = 10 * time.Second
)

// MyOrgChats reads the person's conversations in every organization, or
// in only alone where it names one. A garam that does not serve that
// list answers 404, and each of orgs, or only, is then read by itself,
// without their teams.
func (c *Client) MyOrgChats(ctx context.Context, only string, orgs []string) (OrgChats, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return OrgChats{}, err
	}
	out := OrgChats{Chats: []OrgChat{}}
	params := &platformsdk.ListMyChatsParams{OnlyOrg: optionalText(only)}
	for {
		resp, err := api.ListMyChatsWithResponse(ctx, params)
		if err != nil {
			return OrgChats{}, errorx.Wrap(err, "read the chats", errorx.KindUnavailable)
		}
		if resp.StatusCode() == http.StatusNotFound {
			if only != "" {
				orgs = []string{only}
			}
			return chatsOfEach(ctx, api, orgs, cmp.Or(c.limit, orgChatsWait)), nil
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

// chatsOfEach reads the conversations of each organization by itself,
// several at a time and each within wait. One that cannot be read is
// said as slow or unavailable and keeps nothing of the others back, so
// where every one failed each can still be asked again.
func chatsOfEach(
	ctx context.Context, api *platformsdk.ClientWithResponses, orgs []string, wait time.Duration,
) OrgChats {
	chats := make([][]OrgChat, len(orgs))
	reads := make([]document.OrgRead, len(orgs))
	turns := make(chan struct{}, orgChatsAtOnce)
	var all sync.WaitGroup
	for i, org := range orgs {
		all.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			readCtx, cancel := context.WithTimeout(ctx, wait)
			defer cancel()
			got, err := orgChatsOf(readCtx, api, org)
			state := orgRead
			switch {
			case errors.Is(readCtx.Err(), context.DeadlineExceeded) && err != nil:
				state = "slow"
			case err != nil:
				state = "unavailable"
			}
			chats[i], reads[i] = got, document.OrgRead{Org: org, State: state}
		})
	}
	all.Wait()
	return OrgChats{Chats: append([]OrgChat{}, slices.Concat(chats...)...), Orgs: reads}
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
