package administration

import (
	"context"
	"sort"
)

// Service is what an administrator reads of an organization. Every
// verb needs a signed-in account and the organization's own refusal
// stands where the account may not read it.
type Service interface {
	// Check answers what the signed-in person may do in id, one
	// decision for each check, in the order asked.
	Check(ctx context.Context, id string, checks []Check) ([]Decision, error)
	// Computers answers the clusters and bots of id, each ordered by
	// name.
	Computers(ctx context.Context, id string) (Computers, error)

	// Registrations answers the bot registrations of id in every
	// state, newest first.
	Registrations(ctx context.Context, id string) ([]Registration, error)
	// Registration answers one registration with the SOUL it carries.
	Registration(ctx context.Context, id, slug string) (Registration, error)
	// ApproveBot accepts a member's offer: soulVersion is the version
	// the administrator read, and the organization refuses another.
	ApproveBot(ctx context.Context, id, slug string, soulVersion int) (Registration, error)
	// EndRegistration ends a registration or declines an offer.
	EndRegistration(ctx context.Context, id, slug string) error
	// Invitations answers the invitations to id nobody used, newest
	// first.
	Invitations(ctx context.Context, id string) ([]Invitation, error)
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
