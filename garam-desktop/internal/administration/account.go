package administration

import "context"

// Account is the signed-in account on garam.sh, as far as the
// administration reads it.
type Account interface {
	// SignedIn reports whether an account is signed in.
	SignedIn(ctx context.Context) bool
	// Policies answers org's permission rules.
	Policies(ctx context.Context, org string) ([]Policy, error)
	// Check answers the decision for each of checks, in order.
	Check(ctx context.Context, org string, checks []Check) ([]Decision, error)
	// Clusters answers the operators registered in org.
	Clusters(ctx context.Context, org string) ([]Cluster, error)
	// Bots answers org's bot records.
	Bots(ctx context.Context, org string) ([]Bot, error)
	Oversight
	Rules
}

// Rules is what the signed-in account reads and writes of the
// organization's permission rules. The organization's server checks
// each and its refusal stands.
type Rules interface {
	// Rule reads one rule with its versions.
	Rule(ctx context.Context, org, rule string) (Rule, error)
	// RuleHistory answers one page of the audit records of one rule's
	// writes, newest first; token is the previous page's Next.
	RuleHistory(ctx context.Context, org, rule, token string) (AuditPage, error)
	// RuleNames reads what a rule can be written from.
	RuleNames(ctx context.Context, org string) (Names, error)
	// CheckRule checks a draft and stores nothing.
	CheckRule(ctx context.Context, org string, draft Draft) (Checked, error)
	// TryRule asks one question of a text that is not in use.
	TryRule(ctx context.Context, org string, trial Trial) (Tried, error)
	// CreateRule stores a new draft and answers its id.
	CreateRule(ctx context.Context, org, name, kind, text string) (string, error)
	// SaveRuleVersion stores a version of a rule.
	SaveRuleVersion(ctx context.Context, org, rule, kind, text string) error
	// ActivateRule puts a draft in use.
	ActivateRule(ctx context.Context, org, rule string) error
	// UseRuleVersion makes a stored version current.
	UseRuleVersion(ctx context.Context, org, rule string, version int) error
	// DeleteRule deletes a rule.
	DeleteRule(ctx context.Context, org, rule string) error
}

// Oversight is what the signed-in account reads and decides of the
// organization's bot registrations, audit trail and
// invitations. The organization's server checks each against the
// administrator's role and its refusal stands (#2481).
type Oversight interface {
	// Registrations answers org's bot registrations in every state.
	Registrations(ctx context.Context, org string) ([]Registration, error)
	// Registration answers one registration with its SOUL.
	Registration(ctx context.Context, org, slug string) (Registration, error)
	// ApproveBot accepts the offer, naming the SOUL version read.
	ApproveBot(ctx context.Context, org, slug string, soulVersion int) (Registration, error)
	// EndRegistration ends the registration or declines the offer.
	EndRegistration(ctx context.Context, org, slug string) error
	// BotAccess answers who opened any of org's registered bots, newest
	// first, at most limit, each with its bot's name: one call whatever
	// the number of registrations.
	BotAccess(ctx context.Context, org string, limit int) ([]BotAccess, error)
	// Audit answers one page of audit records; token is the previous
	// page's Next, empty for the first.
	Audit(ctx context.Context, org, token string) (AuditPage, error)
	// Invitations answers the invitations nobody used, newest first.
	Invitations(ctx context.Context, org string) ([]Invitation, error)
	// Invite makes an invitation to join with role.
	Invite(ctx context.Context, org, role string) (Invited, error)
	// Revoke deletes an invitation nobody used.
	Revoke(ctx context.Context, org, id string) error
}
