package handover

import (
	"context"

	"github.com/garamsh/garam/connector/internal/identity"
)

// Registrar spends a token at garam; identity.Service is one.
type Registrar interface {
	Register(ctx context.Context,
		token identity.RegistrationToken) (identity.Record, error)
}
