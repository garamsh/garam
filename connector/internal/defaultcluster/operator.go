package defaultcluster

import (
	"context"

	"github.com/garamsh/garam/connector/internal/identity"
)

// Operator is what garam answers the deployment's operator: the default
// instances and a registration token for each (ADR-0246 decision 3).
type Operator interface {
	// Instances answers the page of instances after the cursor, in the
	// order of their GRNs; an empty cursor starts at the first.
	Instances(ctx context.Context, bearer, after string,
		limit int) (InstancePage, error)
	// RegistrationToken answers a new one-time token for the instance;
	// any token it held is spent.
	RegistrationToken(ctx context.Context, bearer string,
		instance Instance) (identity.RegistrationToken, error)
}
