package connectors

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Requests closes the bots' grant requests for a connector, so none
// asked of one that is gone is granted to another of its identifier;
// message.Service is one.
type Requests interface {
	DeclineAll(ctx context.Context, action permission.Action, resource string) error
}
