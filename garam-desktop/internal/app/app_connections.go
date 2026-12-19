package app

import (
	"context"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// appsOf is the binder of the registered bots' app connections and the
// gateway's token broker (ADR-0346), both nil where the PC runs no
// gateway or has no account to read the connections and ask for the
// tokens with.
func appsOf(platform registeredbot.Platform, registered registeredbot.Service, gateway *egress.Gateway) (*tokenbroker.Binder, *tokenbroker.Broker) {
	p, ok := platform.(tokenbroker.Platform)
	if !ok || gateway == nil {
		return nil, nil
	}
	binder := tokenbroker.NewBinder(registered, p, gateway)
	return binder, tokenbroker.New(tokenbroker.Config{
		Workspaces: binder, Garam: p, Log: slog.Default().With("component", "token-broker"),
	})
}

// appConnections is the bottool.AppConnections of what binder bound.
type appConnections struct {
	binder *tokenbroker.Binder
}

func (a appConnections) For(_ context.Context, bot string) ([]bottool.AppConnection, error) {
	var out []bottool.AppConnection
	for _, app := range a.binder.Of(bot) {
		out = append(out, bottool.AppConnection{Name: app.Connection, Hosts: slices.Clone(app.Hosts), StandIn: egress.AppStandIn(app.Connection)})
	}
	return out, nil
}
