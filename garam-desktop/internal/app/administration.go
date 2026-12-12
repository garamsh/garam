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
	agents, err := a.Client.Agents(ctx, org)
	if err != nil {
		return nil, err
	}
	out := make([]administration.Bot, 0, len(agents))
	for _, g := range agents {
		out = append(out, administration.Bot{
			ID: g.ID, Name: g.Name, Provisioning: g.Provisioning, Runtime: g.Runtime, Since: g.Since,
		})
	}
	return out, nil
}
