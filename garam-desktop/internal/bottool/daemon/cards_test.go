package daemon_test

import (
	"context"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
)

// connectorWorld is what a connector card points at, the one kind asked
// here.
type connectorWorld struct{ cardask.World }

func (connectorWorld) Connector(context.Context, string) (string, bool, error) {
	return "GitHub", true, nil
}

// Name is read for the card of a held mail.
func (connectorWorld) Name(_ context.Context, id string) (string, error) { return id, nil }
