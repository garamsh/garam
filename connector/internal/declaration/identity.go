package declaration

import (
	"context"

	"github.com/garamsh/garam/connector/internal/identity"
)

// Identity is the record the feed is read as; identity.Service is one.
type Identity interface {
	Token(ctx context.Context) (string, error)
	Invalidate(token string)
	Registration() (identity.Record, uint64, bool)
}
