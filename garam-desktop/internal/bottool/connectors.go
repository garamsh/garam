package bottool

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// Connectors is the owner's connectors, the bots given each, and the
// calls of their tools, which the hub makes itself with the token the
// keyring holds. connectors.Service is it.
type Connectors interface {
	List(ctx context.Context) ([]connectors.Connector, error)
	Tools(ctx context.Context, id string) ([]connectors.Tool, error)
	Call(ctx context.Context, id string, c connectors.Call) (connectors.Answer, error)
	// Asks says whether bot's calls of the connector id that are no
	// certain read wait for a press.
	Asks(ctx context.Context, id, bot string) (bool, error)
}
