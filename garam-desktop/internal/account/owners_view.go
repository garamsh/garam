package account

import (
	"context"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// OwnersView is the bottool.OwnersView over the platform: each call
// presents the person's own session, so it names no run of the bot
// (ADR-0481) and the platform decides what the person may see.
type OwnersView struct {
	Client *Client
	Acting Acting
}

var _ bottool.OwnersView = OwnersView{}

// OwnersView is the bottool.OwnersView of the bots that act through p's
// client.
func (p RegisteredBots) OwnersView(acting Acting) bottool.OwnersView {
	return OwnersView{Client: p.Client, Acting: acting}
}

// Title implements bottool.OwnersView.
func (v OwnersView) Title(ctx context.Context, bot, page string) (string, error) {
	a, err := v.Acting.Acting(ctx, bot)
	if err != nil {
		return "", err
	}
	n, err := v.Client.OrgCoworkNode(ctx, a.Organization, page)
	return n.Name, err
}

// Comments implements bottool.OwnersView.
func (v OwnersView) Comments(ctx context.Context, bot, page string, q document.CommentQuery) (document.CommentList, error) {
	a, err := v.Acting.Acting(ctx, bot)
	if err != nil {
		return document.CommentList{}, err
	}
	return v.Client.ListComments(ctx, document.CommentedPage{Space: a.Organization, Page: page}, q)
}

// Names implements bottool.OwnersView.
func (v OwnersView) Names(ctx context.Context, bot string, ids []string) (map[string]string, error) {
	a, err := v.Acting.Acting(ctx, bot)
	if err != nil {
		return nil, err
	}
	api, err := v.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for chunk := range slices.Chunk(ids, lookupAtMost) {
		resp, err := api.LookupContactsWithResponse(ctx, a.Organization, &platformsdk.LookupContactsParams{Id: chunk})
		if err != nil {
			return nil, errorx.Wrap(err, "look up the contacts", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, one := range resp.JSON200.Entries {
			names[one.Id] = deref(one.Contact.Name)
		}
	}
	return names, nil
}
