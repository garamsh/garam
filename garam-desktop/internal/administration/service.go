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
}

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
