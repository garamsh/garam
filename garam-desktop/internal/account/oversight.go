package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// OrgRegistrations lists every bot registration of org, ended ones too.
func (c *Client) OrgRegistrations(ctx context.Context, org string) ([]administration.Registration, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListBotRegistrationsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the registrations", errorx.KindUnavailable)
	}
	// An organization that took the route away has none to answer by it.
	if resp.StatusCode() == http.StatusGone {
		return nil, nil
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	all := make([]administration.Registration, 0, len(resp.JSON200.Bots))
	for _, b := range resp.JSON200.Bots {
		r, err := adminRegistration(b)
		if err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return all, nil
}

// OrgRegistration reads one registration of org with its SOUL.
func (c *Client) OrgRegistration(ctx context.Context, org, slug string) (administration.Registration, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Registration{}, err
	}
	resp, err := api.GetBotRegistrationWithResponse(ctx, org, slug)
	if err != nil {
		return administration.Registration{}, errorx.Wrap(err, "read the registration", errorx.KindUnavailable)
	}
	if s := resp.StatusCode(); s == http.StatusNotFound || s == http.StatusGone {
		return administration.Registration{}, administration.ErrNoRegistration
	}
	if resp.JSON200 == nil {
		return administration.Registration{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return adminRegistration(*resp.JSON200)
}

// ApproveBot accepts the member's offer, naming the SOUL version read.
func (c *Client) ApproveBot(ctx context.Context, org, slug string, soulVersion int) (administration.Registration, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Registration{}, err
	}
	resp, err := api.ApproveBotRegistrationWithResponse(ctx, org, slug, platformsdk.BotApproval{SoulVersion: soulVersion})
	if err != nil {
		return administration.Registration{}, errorx.Wrap(err, "accept the bot", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return administration.Registration{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return adminRegistration(*resp.JSON200)
}

// EndOrgRegistration ends the registration, or declines an offer.
func (c *Client) EndOrgRegistration(ctx context.Context, org, slug string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.EndBotRegistrationWithResponse(ctx, org, slug)
	if err != nil {
		return errorx.Wrap(err, "end the registration", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode/100 != 2 {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Invitations lists every invitation to org nobody used, page by page.
func (c *Client) Invitations(ctx context.Context, org string) ([]administration.Invitation, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	all := []administration.Invitation{}
	params := &platformsdk.ListInvitationsParams{}
	for {
		resp, err := api.ListInvitationsWithResponse(ctx, org, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list the invitations", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, i := range resp.JSON200.Invitations {
			all = append(all, administration.Invitation{
				ID: i.Id.String(), Role: string(i.Role), CreatedBy: i.CreatedByGrn, CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt,
			})
		}
		if resp.JSON200.NextPageToken == nil {
			return all, nil
		}
		params.PageToken = resp.JSON200.NextPageToken
	}
}

func adminRegistration(b platformsdk.RegisteredBot) (administration.Registration, error) {
	slug, err := identifier(b.Grn)
	if err != nil {
		return administration.Registration{}, err
	}
	r := administration.Registration{
		Slug: slug, Name: b.Name, State: string(b.State), Owner: b.Owner.Grn, OwnerName: b.Owner.Name,
		CreatedAt: b.CreatedAt,
	}
	if b.Soul != nil {
		r.Soul = *b.Soul
	}
	if b.SoulVersion != nil {
		r.SoulVersion = *b.SoulVersion
	}
	if b.Isolation != nil {
		r.Isolation = string(*b.Isolation)
	}
	return r, nil
}
