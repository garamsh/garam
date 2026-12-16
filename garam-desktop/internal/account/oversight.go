package account

import (
	"context"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// BotRequests lists the bots org asked its members to create.
func (c *Client) BotRequests(ctx context.Context, org string) ([]administration.BotRequest, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListBotCreationRequestsWithResponse(ctx, org)
	if err != nil {
		return nil, errorx.Wrap(err, "list the requests to create a bot", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	all := make([]administration.BotRequest, 0, len(resp.JSON200.Requests))
	for _, r := range resp.JSON200.Requests {
		all = append(all, adminRequest(r))
	}
	return all, nil
}

// RequestBot asks the member user to create a bot for org.
func (c *Client) RequestBot(ctx context.Context, org, user, name, soul string) (administration.BotRequest, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.BotRequest{}, err
	}
	resp, err := api.RequestBotCreationWithResponse(ctx, org, platformsdk.BotCreationAsk{User: user, Name: name, Soul: soul})
	if err != nil {
		return administration.BotRequest{}, errorx.Wrap(err, "ask for a bot", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return administration.BotRequest{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return adminRequest(*resp.JSON201), nil
}

// WithdrawBotRequest takes back a request nobody answered.
func (c *Client) WithdrawBotRequest(ctx context.Context, org, id string) (administration.BotRequest, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.BotRequest{}, err
	}
	resp, err := api.WithdrawBotCreationRequestWithResponse(ctx, org, id)
	if err != nil {
		return administration.BotRequest{}, errorx.Wrap(err, "withdraw the request to create a bot", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return administration.BotRequest{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return adminRequest(*resp.JSON200), nil
}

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
	if resp.JSON200 == nil {
		return administration.Registration{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return adminRegistration(*resp.JSON200)
}

// InviteBot invites the member user to register a bot named name.
func (c *Client) InviteBot(ctx context.Context, org, user, name string) (administration.Registration, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Registration{}, err
	}
	resp, err := api.InviteBotRegistrationWithResponse(ctx, org, platformsdk.BotInvitation{User: user, Name: name})
	if err != nil {
		return administration.Registration{}, errorx.Wrap(err, "invite the member to register a bot", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return administration.Registration{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return adminRegistration(*resp.JSON201)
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

// BotAccess lists who opened any of org's registered bots, newest
// first, at most limit, in one call.
func (c *Client) BotAccess(ctx context.Context, org string, limit int) ([]administration.BotAccess, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	size := platformsdk.PageSize(limit)
	resp, err := api.ListOrgRegisteredBotAccessWithResponse(ctx, org, &platformsdk.ListOrgRegisteredBotAccessParams{PageSize: &size})
	if err != nil {
		return nil, errorx.Wrap(err, "read who opened the bots", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	all := make([]administration.BotAccess, 0, len(resp.JSON200.Entries))
	for _, e := range resp.JSON200.Entries {
		all = append(all, administration.BotAccess{
			ID: e.Id, Bot: lastSegment(e.Bot), BotName: e.BotName, Actor: string(e.Actor), Target: string(e.Target), OpenedAt: e.OpenedAt,
		})
	}
	return all, nil
}

// AuditRecords reads one page of org's audit records.
func (c *Client) AuditRecords(ctx context.Context, org, token string) (administration.AuditPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.AuditPage{}, err
	}
	params := &platformsdk.ListAuditRecordsParams{}
	if token != "" {
		params.PageToken = &token
	}
	resp, err := api.ListAuditRecordsWithResponse(ctx, org, params)
	if err != nil {
		return administration.AuditPage{}, errorx.Wrap(err, "read the audit records", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return administration.AuditPage{}, refusal(resp.HTTPResponse, resp.Body)
	}
	page := administration.AuditPage{Records: make([]administration.AuditRecord, 0, len(resp.JSON200.Records))}
	if resp.JSON200.NextPageToken != nil {
		page.Next = *resp.JSON200.NextPageToken
	}
	for _, r := range resp.JSON200.Records {
		page.Records = append(page.Records, administration.AuditRecord{
			ID: r.Id, Action: r.Action, Subject: r.Subject, Resource: r.Resource,
			Outcome: r.Outcome, Kind: string(r.Kind), Count: r.Count, LastAt: r.LastAt,
		})
	}
	return page, nil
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

// Invite makes an invitation to join org with role.
func (c *Client) Invite(ctx context.Context, org, role string) (administration.Invited, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return administration.Invited{}, err
	}
	resp, err := api.CreateInvitationWithResponse(ctx, org, platformsdk.InvitationCreate{Role: platformsdk.InvitationCreateRole(role)})
	if err != nil {
		return administration.Invited{}, errorx.Wrap(err, "invite", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return administration.Invited{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return administration.Invited{Token: resp.JSON201.Token, Role: string(resp.JSON201.Role), ExpiresAt: resp.JSON201.ExpiresAt}, nil
}

// Revoke deletes an invitation nobody used.
func (c *Client) Revoke(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return errorx.Wrap(err, "the invitation is not one the platform issued", errorx.KindInvalidArgument)
	}
	resp, err := api.RevokeInvitationWithResponse(ctx, org, parsed)
	if err != nil {
		return errorx.Wrap(err, "revoke the invitation", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode/100 != 2 {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

func adminRequest(r platformsdk.BotCreationRequest) administration.BotRequest {
	return administration.BotRequest{
		ID: r.Id, Name: r.Name, Soul: r.Soul, Person: r.Person.Grn, PersonName: r.Person.Name,
		RequestedBy: r.RequestedBy.Name, State: string(r.State), CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
	}
}

func adminRegistration(b platformsdk.RegisteredBot) (administration.Registration, error) {
	slug, err := identifier(b.Grn)
	if err != nil {
		return administration.Registration{}, err
	}
	r := administration.Registration{
		Slug: slug, Name: b.Name, State: string(b.State), Owner: b.Owner.Grn, OwnerName: b.Owner.Name,
		StartedBy: string(b.StartedBy), CreatedAt: b.CreatedAt,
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
	if b.RunsOn != nil {
		r.RunsOn = string(*b.RunsOn)
	}
	return r, nil
}
