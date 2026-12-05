package declaration

import (
	"context"
	"time"
)

// Feed is interface 4's declarations route. It answers
// identity.ErrUnauthorized to a 401, ErrCursorExpired to a 410 and a
// *identity.ThrottledError to a 429.
type Feed interface {
	// Declarations reads the changes after the cursor, the full set
	// where after is empty, holding the request up to wait where there
	// are none.
	Declarations(ctx context.Context, bearer, after string,
		wait time.Duration) (Page, error)
}
