package githubread

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// Connectors finds the GitHub connector and calls with its sign-in.
type Connectors interface {
	List(ctx context.Context) ([]connectors.Connector, error)
	WithToken(ctx context.Context, id string, call func(connectors.Token) error) error
}
