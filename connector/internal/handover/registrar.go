package handover

import (
	"context"

	"github.com/garamsh/garam/connector/internal/identity"
)

// Registrar spends a token at garam and keeps the claim it came of;
// identity.Service is one.
type Registrar interface {
	Register(ctx context.Context,
		token identity.RegistrationToken) (identity.Record, error)
	LastClaim() identity.Claim
	RecordClaim(ctx context.Context, claim identity.Claim) error
}
