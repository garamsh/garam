package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// secretDecisions are the organizations' decisions, whose Forget drops
// what the secrets keep of them too: a copy of a secret in the egress
// gateway outlives the account no more than the decision it rests on.
type secretDecisions struct {
	orgpolicy.Service
	secrets secret.Service
}

// Forget implements orgpolicy.Service.
func (d secretDecisions) Forget(ctx context.Context, org string) error {
	// The decisions go first, so that none is asked for in between and
	// answered from them.
	err := d.Service.Forget(ctx, org)
	d.secrets.ForgetDecisions()
	return err
}
