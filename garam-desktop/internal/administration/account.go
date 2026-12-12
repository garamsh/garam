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
}
