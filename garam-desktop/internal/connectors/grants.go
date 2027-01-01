package connectors

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Grants keeps who is given a connector, as tool.call grants on its
// identifier, each with whether its bot asks first; permission.Service
// is one.
type Grants interface {
	Grant(ctx context.Context, g permission.Grant) error
	Revoke(ctx context.Context, g permission.Grant) error
	RevokeAll(ctx context.Context, action permission.Action, resource string) error
	SetAsks(ctx context.Context, g permission.Grant, asks bool) error
	Asking(ctx context.Context, action permission.Action, resource string) ([]string, error)
	Check(
		ctx context.Context, principal string, action permission.Action, resource string, about permission.About,
	) (permission.Answer, error)
	Principals(ctx context.Context, action permission.Action, resource string) ([]string, error)
}
