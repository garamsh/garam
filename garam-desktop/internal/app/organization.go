package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// OrganizationService is the organizations this PC joined, the one the
// app works in now, and what each sees of this PC (ADR-0225).
type OrganizationService struct {
	organizations organization.Service
}

// NewOrganizationService returns the service over organizations.
func NewOrganizationService(organizations organization.Service) *OrganizationService {
	return &OrganizationService{organizations: organizations}
}

// Overview answers the current organization, empty for this PC only,
// the joined ones and, while an account is signed in, those it could
// join.
func (s *OrganizationService) Overview(ctx context.Context) (organization.Overview, error) {
	return s.organizations.Overview(ctx)
}

// Join joins one of the signed-in account's organizations and makes it
// current.
func (s *OrganizationService) Join(ctx context.Context, id string) (organization.Joined, error) {
	return s.organizations.Join(ctx, id)
}

// Choose makes a joined organization current, or this PC only for an
// empty id.
func (s *OrganizationService) Choose(ctx context.Context, id string) error {
	return s.organizations.Choose(ctx, id)
}

// SetRepresentative makes bot the one this PC is to the organization,
// whose inbox takes its mail. An empty bot returns to the default.
func (s *OrganizationService) SetRepresentative(ctx context.Context, id, bot string) (organization.Joined, error) {
	return s.organizations.SetRepresentative(ctx, id, bot)
}

// SetPublished shows the organization bots beside the representative.
func (s *OrganizationService) SetPublished(ctx context.Context, id string, bots []string) (organization.Joined, error) {
	return s.organizations.SetPublished(ctx, id, bots)
}

// Leave forgets the organization on this PC. Its bots and documents
// stay.
func (s *OrganizationService) Leave(ctx context.Context, id string) error {
	return s.organizations.Leave(ctx, id)
}

// Role answers the role the signed-in account holds in the
// organization: owner, admin or member, empty while the organization
// does not list it.
func (s *OrganizationService) Role(ctx context.Context, id string) (string, error) {
	return s.organizations.Role(ctx, id)
}

// BotUsage answers the organization's use of the default bot cluster
// this month: the bot-hours used, the limit, where that stands and
// what the organization was told.
func (s *OrganizationService) BotUsage(ctx context.Context, id string) (organization.BotUsage, error) {
	return s.organizations.BotUsage(ctx, id)
}

// ProductOrganizations is the organizations as products belong to them.
type ProductOrganizations struct {
	Organizations organization.Service
}

var _ product.Organizations = ProductOrganizations{}

// Current implements product.Organizations.
func (o ProductOrganizations) Current(ctx context.Context) (string, error) {
	return o.Organizations.Current(ctx)
}

// Joined implements product.Organizations.
func (o ProductOrganizations) Joined(ctx context.Context) ([]string, error) {
	return o.Organizations.IDs(ctx)
}

// AccountOrganizations is the signed-in account's organizations as
// joining reads them. A nil client is an account never signed in.
type AccountOrganizations struct {
	Client *account.Client
}

var _ organization.Account = AccountOrganizations{}

// SignedIn implements organization.Account.
func (a AccountOrganizations) SignedIn(ctx context.Context) bool {
	return a.Client != nil && a.Client.SignedIn(ctx)
}

// Organizations implements organization.Account.
func (a AccountOrganizations) Organizations(ctx context.Context) ([]organization.Organization, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	orgs, err := a.Client.Orgs(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]organization.Organization, 0, len(orgs))
	for _, o := range orgs {
		all = append(all, organization.Organization{ID: o.ID, Name: o.Name})
	}
	return all, nil
}

// Role implements organization.Account.
func (a AccountOrganizations) Role(ctx context.Context, id string) (string, error) {
	if a.Client == nil {
		return "", organization.ErrSignedOut
	}
	return a.Client.Role(ctx, id)
}

// BotUsage implements organization.Account.
func (a AccountOrganizations) BotUsage(ctx context.Context, id string) (organization.BotUsage, error) {
	if a.Client == nil {
		return organization.BotUsage{}, organization.ErrSignedOut
	}
	usage, err := a.Client.BotUsage(ctx, id)
	if err != nil {
		return organization.BotUsage{}, err
	}
	notices := make([]organization.UsageNotice, 0, len(usage.Notices))
	for _, n := range usage.Notices {
		notices = append(notices, organization.UsageNotice{Kind: n.Kind, At: n.At})
	}
	return organization.BotUsage{
		Period: usage.Period, Hours: usage.Hours, Limit: usage.Limit, State: usage.State, Notices: notices,
	}, nil
}
