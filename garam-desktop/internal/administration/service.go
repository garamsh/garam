package administration

import (
	"context"
	"sort"
)

// Service is what an administrator reads of an organization. Every
// verb needs a signed-in account and the organization's own refusal
// stands where the account may not read it.
type Service interface {
	// Policies answers the permission rules of id, ordered by name.
	Policies(ctx context.Context, id string) ([]Policy, error)
	// Check answers what the signed-in person may do in id, one
	// decision for each check, in the order asked.
	Check(ctx context.Context, id string, checks []Check) ([]Decision, error)
	// Computers answers the clusters and bots of id, each ordered by
	// name.
	Computers(ctx context.Context, id string) (Computers, error)

	// BotRequests answers the bots id asked its members to create,
	// newest first.
	BotRequests(ctx context.Context, id string) ([]BotRequest, error)
	// RequestBot asks the member user (a GRN) to create a bot.
	RequestBot(ctx context.Context, id, user, name, soul string) (BotRequest, error)
	// WithdrawBotRequest takes back a request nobody answered.
	WithdrawBotRequest(ctx context.Context, id, request string) (BotRequest, error)
	// Registrations answers the bot registrations of id in every
	// state, newest first.
	Registrations(ctx context.Context, id string) ([]Registration, error)
	// Registration answers one registration with the SOUL it carries.
	Registration(ctx context.Context, id, slug string) (Registration, error)
	// InviteBot invites the member user (a GRN) to register a bot.
	InviteBot(ctx context.Context, id, user, name string) (Registration, error)
	// ApproveBot accepts a member's offer: soulVersion is the version
	// the administrator read, and the organization refuses another.
	ApproveBot(ctx context.Context, id, slug string, soulVersion int) (Registration, error)
	// EndRegistration ends a registration or declines an offer.
	EndRegistration(ctx context.Context, id, slug string) error
	// BotAccess answers every time a registered bot of id was opened,
	// newest first, at most AccessLimit.
	BotAccess(ctx context.Context, id string) ([]BotAccess, error)
	// Audit answers a page of the organization's audit records.
	Audit(ctx context.Context, id, token string) (AuditPage, error)
	// Invitations answers the invitations to id nobody used, newest
	// first.
	Invitations(ctx context.Context, id string) ([]Invitation, error)
	// Invite makes an invitation to join id as admin or member.
	Invite(ctx context.Context, id, role string) (Invited, error)
	// Revoke deletes an invitation nobody used.
	Revoke(ctx context.Context, id, invitation string) error
}

// AccessLimit is how many entries of the access log one read answers.
const AccessLimit = 100

type service struct {
	account Account
}

// NewService returns the Service over account.
func NewService(account Account) Service {
	return &service{account: account}
}

func (s *service) Policies(ctx context.Context, id string) ([]Policy, error) {
	if !s.account.SignedIn(ctx) {
		return nil, ErrSignedOut
	}
	policies, err := s.account.Policies(ctx, id)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(policies, func(i, j int) bool { return policies[i].Name < policies[j].Name })
	return policies, nil
}

func (s *service) Check(ctx context.Context, id string, checks []Check) ([]Decision, error) {
	if !s.account.SignedIn(ctx) {
		return nil, ErrSignedOut
	}
	if len(checks) == 0 {
		return []Decision{}, nil
	}
	return s.account.Check(ctx, id, checks)
}

func (s *service) Computers(ctx context.Context, id string) (Computers, error) {
	if !s.account.SignedIn(ctx) {
		return Computers{}, ErrSignedOut
	}
	clusters, err := s.account.Clusters(ctx, id)
	if err != nil {
		return Computers{}, err
	}
	bots, err := s.account.Bots(ctx, id)
	if err != nil {
		return Computers{}, err
	}
	sort.SliceStable(clusters, func(i, j int) bool { return clusters[i].Name < clusters[j].Name })
	sort.SliceStable(bots, func(i, j int) bool { return bots[i].Name < bots[j].Name })
	return Computers{Clusters: clusters, Bots: bots}, nil
}

func (s *service) BotRequests(ctx context.Context, id string) ([]BotRequest, error) {
	if !s.account.SignedIn(ctx) {
		return nil, ErrSignedOut
	}
	all, err := s.account.BotRequests(ctx, id)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	return all, nil
}

func (s *service) RequestBot(ctx context.Context, id, user, name, soul string) (BotRequest, error) {
	if !s.account.SignedIn(ctx) {
		return BotRequest{}, ErrSignedOut
	}
	return s.account.RequestBot(ctx, id, user, name, soul)
}

func (s *service) WithdrawBotRequest(ctx context.Context, id, request string) (BotRequest, error) {
	if !s.account.SignedIn(ctx) {
		return BotRequest{}, ErrSignedOut
	}
	return s.account.WithdrawBotRequest(ctx, id, request)
}

func (s *service) Registrations(ctx context.Context, id string) ([]Registration, error) {
	if !s.account.SignedIn(ctx) {
		return nil, ErrSignedOut
	}
	all, err := s.account.Registrations(ctx, id)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	return all, nil
}

func (s *service) Registration(ctx context.Context, id, slug string) (Registration, error) {
	if !s.account.SignedIn(ctx) {
		return Registration{}, ErrSignedOut
	}
	return s.account.Registration(ctx, id, slug)
}

func (s *service) InviteBot(ctx context.Context, id, user, name string) (Registration, error) {
	if !s.account.SignedIn(ctx) {
		return Registration{}, ErrSignedOut
	}
	return s.account.InviteBot(ctx, id, user, name)
}

func (s *service) ApproveBot(ctx context.Context, id, slug string, soulVersion int) (Registration, error) {
	if !s.account.SignedIn(ctx) {
		return Registration{}, ErrSignedOut
	}
	return s.account.ApproveBot(ctx, id, slug, soulVersion)
}

func (s *service) EndRegistration(ctx context.Context, id, slug string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.EndRegistration(ctx, id, slug)
}

// BotAccess reads the log of each registration that was ever active
// and merges them: a registration an administrator never accepted has
// no log to read.
func (s *service) BotAccess(ctx context.Context, id string) ([]BotAccess, error) {
	if !s.account.SignedIn(ctx) {
		return nil, ErrSignedOut
	}
	registrations, err := s.account.Registrations(ctx, id)
	if err != nil {
		return nil, err
	}
	all := []BotAccess{}
	for _, r := range registrations {
		if r.State != "active" && r.State != "ended" {
			continue
		}
		entries, err := s.account.BotAccess(ctx, id, r.Slug)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			e.BotName = r.Name
			all = append(all, e)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].OpenedAt.After(all[j].OpenedAt) })
	if len(all) > AccessLimit {
		all = all[:AccessLimit]
	}
	return all, nil
}

func (s *service) Audit(ctx context.Context, id, token string) (AuditPage, error) {
	if !s.account.SignedIn(ctx) {
		return AuditPage{}, ErrSignedOut
	}
	return s.account.Audit(ctx, id, token)
}

func (s *service) Invitations(ctx context.Context, id string) ([]Invitation, error) {
	if !s.account.SignedIn(ctx) {
		return nil, ErrSignedOut
	}
	all, err := s.account.Invitations(ctx, id)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	return all, nil
}

func (s *service) Invite(ctx context.Context, id, role string) (Invited, error) {
	if !s.account.SignedIn(ctx) {
		return Invited{}, ErrSignedOut
	}
	return s.account.Invite(ctx, id, role)
}

func (s *service) Revoke(ctx context.Context, id, invitation string) error {
	if !s.account.SignedIn(ctx) {
		return ErrSignedOut
	}
	return s.account.Revoke(ctx, id, invitation)
}
