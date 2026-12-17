package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/administration"
)

// AdministrationService is what an administrator reads of the
// organization from garam: its permission rules, what the signed-in
// person may do there, and the clusters and bots it holds.
type AdministrationService struct {
	administration administration.Service
}

// NewAdministrationService returns the service over administration.
func NewAdministrationService(a administration.Service) *AdministrationService {
	return &AdministrationService{administration: a}
}

// Policies answers the permission rules of the organization.
func (s *AdministrationService) Policies(ctx context.Context, id string) ([]administration.Policy, error) {
	return s.administration.Policies(ctx, id)
}

// Check answers what the signed-in person may do in the organization,
// one decision for each check.
func (s *AdministrationService) Check(ctx context.Context, id string, checks []administration.Check) ([]administration.Decision, error) {
	return s.administration.Check(ctx, id, checks)
}

// Computers answers the clusters and bots of the organization.
func (s *AdministrationService) Computers(ctx context.Context, id string) (administration.Computers, error) {
	return s.administration.Computers(ctx, id)
}

// BotRequests answers the bots the organization asked its members to create.
func (s *AdministrationService) BotRequests(ctx context.Context, id string) ([]administration.BotRequest, error) {
	return s.administration.BotRequests(ctx, id)
}

// RequestBot asks the member user, a GRN, to create a bot for the organization.
func (s *AdministrationService) RequestBot(ctx context.Context, id, user, name, soul string) (administration.BotRequest, error) {
	return s.administration.RequestBot(ctx, id, user, name, soul)
}

// WithdrawBotRequest takes back a request nobody answered.
func (s *AdministrationService) WithdrawBotRequest(ctx context.Context, id, request string) (administration.BotRequest, error) {
	return s.administration.WithdrawBotRequest(ctx, id, request)
}

// Registrations answers the organization's bot registrations in every state.
func (s *AdministrationService) Registrations(ctx context.Context, id string) ([]administration.Registration, error) {
	return s.administration.Registrations(ctx, id)
}

// Registration answers one registration with the SOUL it carries.
func (s *AdministrationService) Registration(ctx context.Context, id, slug string) (administration.Registration, error) {
	return s.administration.Registration(ctx, id, slug)
}

// InviteBot invites the member user, a GRN, to register a bot.
func (s *AdministrationService) InviteBot(ctx context.Context, id, user, name string) (administration.Registration, error) {
	return s.administration.InviteBot(ctx, id, user, name)
}

// ApproveBot accepts a member's offer, naming the SOUL version read.
func (s *AdministrationService) ApproveBot(ctx context.Context, id, slug string, soulVersion int) (administration.Registration, error) {
	return s.administration.ApproveBot(ctx, id, slug, soulVersion)
}

// EndRegistration ends a registration or declines an offer.
func (s *AdministrationService) EndRegistration(ctx context.Context, id, slug string) error {
	return s.administration.EndRegistration(ctx, id, slug)
}

// BotAccess answers every time a registered bot of the organization was opened.
func (s *AdministrationService) BotAccess(ctx context.Context, id string) (administration.AccessLog, error) {
	return s.administration.BotAccess(ctx, id)
}

// Audit answers a page of the organization's audit records.
func (s *AdministrationService) Audit(ctx context.Context, id, token string) (administration.AuditPage, error) {
	return s.administration.Audit(ctx, id, token)
}

// Invitations answers the invitations to the organization nobody used.
func (s *AdministrationService) Invitations(ctx context.Context, id string) ([]administration.Invitation, error) {
	return s.administration.Invitations(ctx, id)
}

// Invite makes an invitation to join the organization as admin or member.
func (s *AdministrationService) Invite(ctx context.Context, id, role string) (administration.Invited, error) {
	return s.administration.Invite(ctx, id, role)
}

// Revoke deletes an invitation nobody used.
func (s *AdministrationService) Revoke(ctx context.Context, id, invitation string) error {
	return s.administration.Revoke(ctx, id, invitation)
}

// AccountAdministration is the signed-in account as the administration
// reads it. A nil client is an account never signed in.
type AccountAdministration struct {
	Client *account.Client
}

var _ administration.Account = AccountAdministration{}

// SignedIn implements administration.Account.
func (a AccountAdministration) SignedIn(ctx context.Context) bool {
	return a.Client != nil && a.Client.SignedIn(ctx)
}

// Policies implements administration.Account.
func (a AccountAdministration) Policies(ctx context.Context, org string) ([]administration.Policy, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	policies, err := a.Client.Policies(ctx, org)
	if err != nil {
		return nil, err
	}
	out := make([]administration.Policy, 0, len(policies))
	for _, p := range policies {
		out = append(out, administration.Policy{ID: p.ID, Name: p.Name, Kind: p.Kind, Status: p.Status, Version: p.Version})
	}
	return out, nil
}

// Check implements administration.Account.
func (a AccountAdministration) Check(ctx context.Context, org string, checks []administration.Check) ([]administration.Decision, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	asked := make([]account.Check, 0, len(checks))
	for _, c := range checks {
		asked = append(asked, account.Check{Action: c.Action, ResourceType: c.ResourceType, Resource: c.Resource})
	}
	decisions, err := a.Client.CheckPermissions(ctx, org, asked)
	if err != nil {
		return nil, err
	}
	out := make([]administration.Decision, 0, len(decisions))
	for i, d := range decisions {
		out = append(out, administration.Decision{Check: checks[i], Decision: d.Decision})
	}
	return out, nil
}

// Clusters implements administration.Account.
func (a AccountAdministration) Clusters(ctx context.Context, org string) ([]administration.Cluster, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	operators, err := a.Client.Operators(ctx, org)
	if err != nil {
		return nil, err
	}
	out := make([]administration.Cluster, 0, len(operators))
	for _, o := range operators {
		out = append(out, administration.Cluster{
			ID: o.ID, Name: o.Name, Description: o.Description, Manager: o.Manager,
			Controlled: o.Controlled, CreatedAt: o.CreatedAt,
		})
	}
	return out, nil
}

// Bots implements administration.Account.
func (a AccountAdministration) Bots(ctx context.Context, org string) ([]administration.Bot, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	records, err := a.Client.BotRecords(ctx, org)
	if err != nil {
		return nil, err
	}
	out := make([]administration.Bot, 0, len(records))
	for _, g := range records {
		out = append(out, administration.Bot{
			ID: g.ID, Name: g.Name, Provisioning: g.Provisioning, Runtime: g.Runtime, Since: g.Since,
		})
	}
	return out, nil
}

// BotRequests implements administration.Account.
func (a AccountAdministration) BotRequests(ctx context.Context, org string) ([]administration.BotRequest, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	return a.Client.BotRequests(ctx, org)
}

// RequestBot implements administration.Account.
func (a AccountAdministration) RequestBot(ctx context.Context, org, user, name, soul string) (administration.BotRequest, error) {
	if a.Client == nil {
		return administration.BotRequest{}, administration.ErrSignedOut
	}
	return a.Client.RequestBot(ctx, org, user, name, soul)
}

// WithdrawBotRequest implements administration.Account.
func (a AccountAdministration) WithdrawBotRequest(ctx context.Context, org, id string) (administration.BotRequest, error) {
	if a.Client == nil {
		return administration.BotRequest{}, administration.ErrSignedOut
	}
	return a.Client.WithdrawBotRequest(ctx, org, id)
}

// Registrations implements administration.Account.
func (a AccountAdministration) Registrations(ctx context.Context, org string) ([]administration.Registration, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	return a.Client.OrgRegistrations(ctx, org)
}

// Registration implements administration.Account.
func (a AccountAdministration) Registration(ctx context.Context, org, slug string) (administration.Registration, error) {
	if a.Client == nil {
		return administration.Registration{}, administration.ErrSignedOut
	}
	return a.Client.OrgRegistration(ctx, org, slug)
}

// InviteBot implements administration.Account.
func (a AccountAdministration) InviteBot(ctx context.Context, org, user, name string) (administration.Registration, error) {
	if a.Client == nil {
		return administration.Registration{}, administration.ErrSignedOut
	}
	return a.Client.InviteBot(ctx, org, user, name)
}

// ApproveBot implements administration.Account.
func (a AccountAdministration) ApproveBot(ctx context.Context, org, slug string, soulVersion int) (administration.Registration, error) {
	if a.Client == nil {
		return administration.Registration{}, administration.ErrSignedOut
	}
	return a.Client.ApproveBot(ctx, org, slug, soulVersion)
}

// BotAccess implements administration.Account.
func (a AccountAdministration) BotAccess(ctx context.Context, org string, limit int) ([]administration.BotAccess, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	return a.Client.BotAccess(ctx, org, limit)
}

// Audit implements administration.Account.
func (a AccountAdministration) Audit(ctx context.Context, org, token string) (administration.AuditPage, error) {
	if a.Client == nil {
		return administration.AuditPage{}, administration.ErrSignedOut
	}
	return a.Client.AuditRecords(ctx, org, token)
}

// Invitations implements administration.Account.
func (a AccountAdministration) Invitations(ctx context.Context, org string) ([]administration.Invitation, error) {
	if a.Client == nil {
		return nil, administration.ErrSignedOut
	}
	return a.Client.Invitations(ctx, org)
}

// Invite implements administration.Account.
func (a AccountAdministration) Invite(ctx context.Context, org, role string) (administration.Invited, error) {
	if a.Client == nil {
		return administration.Invited{}, administration.ErrSignedOut
	}
	return a.Client.Invite(ctx, org, role)
}

// EndRegistration implements administration.Account.
func (a AccountAdministration) EndRegistration(ctx context.Context, org, slug string) error {
	if a.Client == nil {
		return administration.ErrSignedOut
	}
	return a.Client.EndOrgRegistration(ctx, org, slug)
}

// Revoke implements administration.Account.
func (a AccountAdministration) Revoke(ctx context.Context, org, id string) error {
	if a.Client == nil {
		return administration.ErrSignedOut
	}
	return a.Client.Revoke(ctx, org, id)
}
