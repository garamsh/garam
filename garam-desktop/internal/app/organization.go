package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// OrganizationService is the organizations this PC joined, the one the
// app works in now, and what each sees of this PC (ADR-0225).
type OrganizationService struct {
	organizations organization.Service
	decisions     orgpolicy.Service
}

// NewOrganizationService returns the service over organizations, which
// drops what an organization decided about this PC's bots when this PC
// leaves it.
func NewOrganizationService(organizations organization.Service, decisions orgpolicy.Service) *OrganizationService {
	return &OrganizationService{organizations: organizations, decisions: decisions}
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

// EndRegistration ends a bot's registration with the organization; the
// bot and its memory stay with this PC.
func (s *OrganizationService) EndRegistration(ctx context.Context, id, bot string) (organization.Joined, error) {
	return s.organizations.EndRegistration(ctx, id, bot)
}

// SetRegistered registers the bots with the organization beside the representative.
func (s *OrganizationService) SetRegistered(ctx context.Context, id string, bots []string) (organization.Joined, error) {
	return s.organizations.SetRegistered(ctx, id, bots)
}

// Leave forgets the organization on this PC. Its bots and documents
// stay.
func (s *OrganizationService) Leave(ctx context.Context, id string) error {
	if err := s.organizations.Leave(ctx, id); err != nil {
		return err
	}
	return s.decisions.Forget(ctx, id)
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

// Members answers the organization's people with their roles.
func (s *OrganizationService) Members(ctx context.Context, id string) ([]organization.Member, error) {
	return s.organizations.Members(ctx, id)
}

// SetMemberRole changes a member's role in the organization.
func (s *OrganizationService) SetMemberRole(ctx context.Context, id, member, role string) error {
	return s.organizations.SetMemberRole(ctx, id, member, role)
}

// RemoveMember removes a member from the organization with their
// teams and projects there.
func (s *OrganizationService) RemoveMember(ctx context.Context, id, member string) error {
	return s.organizations.RemoveMember(ctx, id, member)
}

// TransferOwnership hands the signed-in account's ownership of the
// organization to member.
func (s *OrganizationService) TransferOwnership(ctx context.Context, id, member string) error {
	return s.organizations.TransferOwnership(ctx, id, member)
}

// LeaveMembership makes the signed-in account leave the organization
// on the platform. It does not forget the organization on this PC; Leave
// does.
func (s *OrganizationService) LeaveMembership(ctx context.Context, id string) error {
	return s.organizations.LeaveMembership(ctx, id)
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

// Owner implements organization.Account.
func (a AccountOrganizations) Owner(ctx context.Context) string {
	if a.Client == nil {
		return ""
	}
	me, err := a.Client.Me(ctx)
	if err != nil {
		return ""
	}
	return me.Name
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

// Members implements organization.Account.
func (a AccountOrganizations) Members(ctx context.Context, id string) ([]organization.Member, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	listed, err := a.Client.Members(ctx, id)
	if err != nil {
		return nil, err
	}
	members := make([]organization.Member, 0, len(listed))
	for _, m := range listed {
		members = append(members, organization.Member{ID: m.ID, Name: m.Name, Role: m.Role, Since: m.Since, You: m.You})
	}
	return members, nil
}

// SetMemberRole implements organization.Account.
func (a AccountOrganizations) SetMemberRole(ctx context.Context, id, member, role string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.SetMemberRole(ctx, id, member, role)
}

// RemoveMember implements organization.Account.
func (a AccountOrganizations) RemoveMember(ctx context.Context, id, member string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.RemoveMember(ctx, id, member)
}

// TransferOwnership implements organization.Account.
func (a AccountOrganizations) TransferOwnership(ctx context.Context, id, member string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.TransferOwnership(ctx, id, member)
}

// LeaveOrg implements organization.Account.
func (a AccountOrganizations) LeaveOrg(ctx context.Context, id string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.LeaveOrg(ctx, id)
}

var _ orgpolicy.Platform = AccountOrganizations{}

// Account implements orgpolicy.Platform.
func (a AccountOrganizations) Account(ctx context.Context) (string, error) {
	if a.Client == nil {
		return "", organization.ErrSignedOut
	}
	return a.Client.Identity(ctx)
}

// CheckBot implements orgpolicy.Platform.
func (a AccountOrganizations) CheckBot(
	ctx context.Context, org, bot string, checks []orgpolicy.Check,
) ([]orgpolicy.Answer, error) {
	if a.Client == nil {
		return nil, organization.ErrSignedOut
	}
	asked := make([]account.BotCheck, len(checks))
	for i, c := range checks {
		asked[i] = account.BotCheck{Action: string(c.Action), Target: c.Target}
	}
	decided, err := a.Client.CheckBot(ctx, org, bot, asked)
	if err != nil {
		return nil, err
	}
	answers := make([]orgpolicy.Answer, len(decided))
	for i, d := range decided {
		answers[i] = orgpolicy.Answer{
			Check: orgpolicy.Check{Action: orgpolicy.Action(d.Action), Target: d.Target}, Allow: d.Allow,
		}
	}
	return answers, nil
}
