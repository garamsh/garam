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

// Registrations answers the organization's bot registrations in every state.
func (s *AdministrationService) Registrations(ctx context.Context, id string) ([]administration.Registration, error) {
	return s.administration.Registrations(ctx, id)
}

// Registration answers one registration with the SOUL it carries.
func (s *AdministrationService) Registration(ctx context.Context, id, slug string) (administration.Registration, error) {
	return s.administration.Registration(ctx, id, slug)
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

// Rule is administration.Service's Rule.
func (s *AdministrationService) Rule(ctx context.Context, id string, rule string) (administration.Rule, error) {
	return s.administration.Rule(ctx, id, rule)
}

// RuleNames is administration.Service's RuleNames.
func (s *AdministrationService) RuleNames(ctx context.Context, id string) (administration.Names, error) {
	return s.administration.RuleNames(ctx, id)
}

// CheckRule is administration.Service's CheckRule.
func (s *AdministrationService) CheckRule(ctx context.Context, id string, draft administration.Draft) (administration.Checked, error) {
	return s.administration.CheckRule(ctx, id, draft)
}

// TryRule is administration.Service's TryRule.
func (s *AdministrationService) TryRule(ctx context.Context, id string, trial administration.Trial) (administration.Tried, error) {
	return s.administration.TryRule(ctx, id, trial)
}

// CreateRule is administration.Service's CreateRule.
func (s *AdministrationService) CreateRule(ctx context.Context, id string, name, kind, text string) (string, error) {
	return s.administration.CreateRule(ctx, id, name, kind, text)
}

// SaveRuleVersion is administration.Service's SaveRuleVersion.
func (s *AdministrationService) SaveRuleVersion(ctx context.Context, id string, rule, kind, text string) error {
	return s.administration.SaveRuleVersion(ctx, id, rule, kind, text)
}

// ActivateRule is administration.Service's ActivateRule.
func (s *AdministrationService) ActivateRule(ctx context.Context, id string, rule string) error {
	return s.administration.ActivateRule(ctx, id, rule)
}

// UseRuleVersion is administration.Service's UseRuleVersion.
func (s *AdministrationService) UseRuleVersion(ctx context.Context, id string, rule string, version int) error {
	return s.administration.UseRuleVersion(ctx, id, rule, version)
}

// DeleteRule is administration.Service's DeleteRule.
func (s *AdministrationService) DeleteRule(ctx context.Context, id string, rule string) error {
	return s.administration.DeleteRule(ctx, id, rule)
}

// RuleHistory is administration.Service's RuleHistory.
func (s *AdministrationService) RuleHistory(ctx context.Context, id, rule, token string) (administration.AuditPage, error) {
	return s.administration.RuleHistory(ctx, id, rule, token)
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
	return a.Client.Policies(ctx, org)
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

// Rule implements administration.Account.
func (a AccountAdministration) Rule(ctx context.Context, org string, rule string) (administration.Rule, error) {
	if a.Client == nil {
		return administration.Rule{}, administration.ErrSignedOut
	}
	return a.Client.Rule(ctx, org, rule)
}

// RuleNames implements administration.Account.
func (a AccountAdministration) RuleNames(ctx context.Context, org string) (administration.Names, error) {
	if a.Client == nil {
		return administration.Names{}, administration.ErrSignedOut
	}
	return a.Client.RuleNames(ctx, org)
}

// CheckRule implements administration.Account.
func (a AccountAdministration) CheckRule(ctx context.Context, org string, draft administration.Draft) (administration.Checked, error) {
	if a.Client == nil {
		return administration.Checked{}, administration.ErrSignedOut
	}
	return a.Client.CheckRule(ctx, org, draft)
}

// TryRule implements administration.Account.
func (a AccountAdministration) TryRule(ctx context.Context, org string, trial administration.Trial) (administration.Tried, error) {
	if a.Client == nil {
		return administration.Tried{}, administration.ErrSignedOut
	}
	return a.Client.TryRule(ctx, org, trial)
}

// CreateRule implements administration.Account.
func (a AccountAdministration) CreateRule(ctx context.Context, org string, name, kind, text string) (string, error) {
	if a.Client == nil {
		return "", administration.ErrSignedOut
	}
	return a.Client.CreateRule(ctx, org, name, kind, text)
}

// SaveRuleVersion implements administration.Account.
func (a AccountAdministration) SaveRuleVersion(ctx context.Context, org string, rule, kind, text string) error {
	if a.Client == nil {
		return administration.ErrSignedOut
	}
	return a.Client.SaveRuleVersion(ctx, org, rule, kind, text)
}

// ActivateRule implements administration.Account.
func (a AccountAdministration) ActivateRule(ctx context.Context, org string, rule string) error {
	if a.Client == nil {
		return administration.ErrSignedOut
	}
	return a.Client.ActivateRule(ctx, org, rule)
}

// UseRuleVersion implements administration.Account.
func (a AccountAdministration) UseRuleVersion(ctx context.Context, org string, rule string, version int) error {
	if a.Client == nil {
		return administration.ErrSignedOut
	}
	return a.Client.UseRuleVersion(ctx, org, rule, version)
}

// DeleteRule implements administration.Account.
func (a AccountAdministration) DeleteRule(ctx context.Context, org string, rule string) error {
	if a.Client == nil {
		return administration.ErrSignedOut
	}
	return a.Client.DeleteRule(ctx, org, rule)
}

// RuleHistory implements administration.Account.
func (a AccountAdministration) RuleHistory(ctx context.Context, org, rule, token string) (administration.AuditPage, error) {
	if a.Client == nil {
		return administration.AuditPage{}, administration.ErrSignedOut
	}
	return a.Client.RuleHistory(ctx, org, rule, token)
}
