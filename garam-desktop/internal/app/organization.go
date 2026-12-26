package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// OrganizationService is the organizations this PC joined, the one the
// app works in now, and what each sees of this PC (ADR-0225).
type OrganizationService struct {
	organizations organization.Service
	decisions     orgpolicy.Service
	registered    Registrations
	// left drop what else was kept of an organization.
	left []func(ctx context.Context, organization string) error
	// following holds one read of the account's list at a time, so that
	// an organization is taken out once.
	following sync.Mutex
}

// Registrations ends the registrations of the bots registered with an
// organization this PC leaves.
type Registrations interface {
	Leave(ctx context.Context, organization string) error
}

// NewOrganizationService returns the service over organizations, which
// drops what an organization decided about this PC's bots, and ends the
// registrations of its registered bots, when this PC leaves it. A nil
// registered has none to end. Each of left drops what else is kept of
// it.
func NewOrganizationService(
	organizations organization.Service, decisions orgpolicy.Service, registered Registrations,
	left ...func(ctx context.Context, organization string) error,
) *OrganizationService {
	return &OrganizationService{
		organizations: organizations, decisions: decisions, registered: registered, left: left,
	}
}

// Overview reads the signed-in account's organizations, keeps this PC's
// list as it says (ADR-0434) and answers it. Signed out, and after an
// account change until the list is read again, it lists none.
func (s *OrganizationService) Overview(ctx context.Context) (organization.Overview, error) {
	gone, unread := s.follow(ctx)
	o, err := s.organizations.Overview(ctx)
	if err != nil {
		return organization.Overview{}, err
	}
	o.Unread = unread != nil
	confirmed, err := s.organizations.Confirmed(ctx)
	if err != nil {
		return organization.Overview{}, err
	}
	if (!o.SignedIn && !o.KeyringLocked) || !confirmed {
		o.Current, o.Joined = "", []organization.Joined{}
	}
	// One whose bots could not be cut off yet is kept for the next read,
	// and not shown meanwhile.
	o.Joined = slices.DeleteFunc(o.Joined, func(j organization.Joined) bool { return slices.Contains(gone, j.ID) })
	if slices.Contains(gone, o.Current) {
		o.Current = ""
	}
	return o, nil
}

// listWithin bounds a read of the account's organizations.
const listWithin = 15 * time.Second

// follow takes what the account's list says, and answers the
// organizations it no longer holds.
func (s *OrganizationService) follow(ctx context.Context) ([]string, error) {
	s.following.Lock()
	defer s.following.Unlock()
	// The page waits for this read, and so does the next one.
	reading, cancel := context.WithTimeout(ctx, listWithin)
	defer cancel()
	gone, err := s.organizations.Follow(reading)
	if err != nil {
		slog.WarnContext(ctx, "the account's organizations could not be read", "error", err)
		return nil, err
	}
	for _, id := range gone {
		if err := s.Leave(ctx, id); err != nil {
			slog.WarnContext(ctx, "an organization the account is no longer in could not be taken out", "error", err)
		}
	}
	return gone, nil
}

// Choose makes a joined organization current, or this PC only for an
// empty id.
func (s *OrganizationService) Choose(ctx context.Context, id string) error {
	return s.organizations.Choose(ctx, id)
}

// Leave forgets the organization on this PC and ends the registrations
// of its registered bots, which are unlinked as if the organization had
// ended them (ADR-0251). Its other bots and documents stay.
func (s *OrganizationService) Leave(ctx context.Context, id string) error {
	// The bots are cut off first and the organization forgotten last, so
	// that a step that fails is taken again by the next read.
	if s.registered != nil {
		if err := s.registered.Leave(ctx, id); err != nil {
			return err
		}
	}
	if err := s.decisions.Forget(ctx, id); err != nil {
		return err
	}
	for _, drop := range s.left {
		if err := drop(ctx, id); err != nil {
			return err
		}
	}
	return s.organizations.Leave(ctx, id)
}

// Role answers the role the signed-in account holds in the
// organization: owner, admin or member, empty while the organization
// does not list it.
func (s *OrganizationService) Role(ctx context.Context, id string) (string, error) {
	return s.organizations.Role(ctx, id)
}

// BotUsage answers the stops of the organization's bots this month,
// as the notices the organization was told.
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

// Profile answers what garam says of the organization.
func (s *OrganizationService) Profile(ctx context.Context, id string) (organization.Profile, error) {
	return s.organizations.Profile(ctx, id)
}

// Rename gives the organization another name.
func (s *OrganizationService) Rename(ctx context.Context, id, name string) error {
	return s.organizations.Rename(ctx, id, name)
}

// SetErrands turns on or off whether members may give their own bots
// the organization's tasks.
func (s *OrganizationService) SetErrands(ctx context.Context, id string, on bool) error {
	return s.organizations.SetErrands(ctx, id, on)
}

// AccountOrganizations is the signed-in account's organizations as
// joining reads them. A nil client is an account never signed in.
type AccountOrganizations struct {
	Client *account.Client
}

var _ organization.Account = AccountOrganizations{}

// SignedIn implements organization.Account. An account garam is out of
// reach to renew is signed in: what it asks for fails, and the list kept
// stays.
func (a AccountOrganizations) SignedIn(ctx context.Context) bool {
	return a.Client != nil && a.Client.HasSession(ctx)
}

// KeyringLocked implements organization.Account.
func (a AccountOrganizations) KeyringLocked(ctx context.Context) bool {
	if a.Client == nil {
		return false
	}
	_, err := a.Client.ReadSignedIn(ctx)
	return errors.Is(err, secret.ErrKeyringLocked)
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
		notices = append(notices, organization.UsageNotice{Kind: n.Kind, At: n.At, Bot: n.Bot})
	}
	return organization.BotUsage{
		Period: usage.Period, Notices: notices,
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

// Profile implements organization.Account.
func (a AccountOrganizations) Profile(ctx context.Context, id string) (organization.Profile, error) {
	if a.Client == nil {
		return organization.Profile{}, organization.ErrSignedOut
	}
	read, err := a.Client.Org(ctx, id)
	if err != nil {
		return organization.Profile{}, err
	}
	return organization.Profile{Name: read.Name, Errands: read.Errands}, nil
}

// RenameOrg implements organization.Account.
func (a AccountOrganizations) RenameOrg(ctx context.Context, id, name string) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.RenameOrg(ctx, id, name)
}

// SetErrands implements organization.Account.
func (a AccountOrganizations) SetErrands(ctx context.Context, id string, on bool) error {
	if a.Client == nil {
		return organization.ErrSignedOut
	}
	return a.Client.SetOrgErrands(ctx, id, on)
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
