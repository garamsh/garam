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
	// Rule answers one rule with its versions.
	Rule(ctx context.Context, org, rule string) (Rule, error)
	// RuleNames answers what a rule of org can be written from.
	RuleNames(ctx context.Context, org string) (Names, error)
	// CheckRule checks a draft and stores nothing.
	CheckRule(ctx context.Context, org string, draft Draft) (Checked, error)
	// TryRule asks one question of a text that is not in use.
	TryRule(ctx context.Context, org string, trial Trial) (Tried, error)
	// CreateRule stores a rule as a draft, which decides nothing, and
	// answers its id.
	CreateRule(ctx context.Context, org, name, kind, text string) (string, error)
	// SaveRuleVersion stores a version, which decides nothing until it
	// is put in use.
	SaveRuleVersion(ctx context.Context, org, rule, kind, text string) error
	// ActivateRule puts a draft in use.
	ActivateRule(ctx context.Context, org, rule string) error
	// UseRuleVersion makes a stored version the current one.
	UseRuleVersion(ctx context.Context, org, rule string, version int) error
	// DeleteRule deletes a rule.
	DeleteRule(ctx context.Context, org, rule string) error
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
	// BotAccess answers every time a registered bot of id was opened,
	// newest first, at most AccessLimit.
	BotAccess(ctx context.Context, id string) (AccessLog, error)
	// RuleHistory answers a page of the records of one rule's writes.
	RuleHistory(ctx context.Context, org, rule, token string) (AuditPage, error)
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

// BotAccess reads the access log of every registered bot of the
// organization in one call, whatever the number of registrations; the
// organization's server checks it and its refusal stands whole.
func (s *service) BotAccess(ctx context.Context, id string) (AccessLog, error) {
	if !s.account.SignedIn(ctx) {
		return AccessLog{}, ErrSignedOut
	}
	entries, err := s.account.BotAccess(ctx, id, AccessLimit)
	if err != nil {
		return AccessLog{}, err
	}
	if entries == nil {
		entries = []BotAccess{}
	}
	return AccessLog{Entries: entries}, nil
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
