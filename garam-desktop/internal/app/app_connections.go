package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// appPlatform is garam as the account reads an organization's app
// connections and asks for their tokens. account.RegisteredBots is it.
type appPlatform interface {
	ConnectionToken(ctx context.Context, acting registeredbot.Acting, connection string) (account.ConnectionToken, error)
	AppConnections(ctx context.Context, organization string) ([]account.AppConnection, error)
}

// appsOf is the binder of the registered bots' app connections and the
// gateway's token broker (ADR-0346), both nil where the PC runs no
// gateway or has no account to read the connections and ask for the
// tokens with.
func appsOf(platform registeredbot.Platform, registered registeredbot.Service, gateway *egress.Gateway) (*tokenbroker.Binder, *tokenbroker.Broker) {
	p, ok := platform.(appPlatform)
	if !ok || gateway == nil {
		return nil, nil
	}
	garam := brokerPlatform{account: p}
	binder := tokenbroker.NewBinder(registered, garam, gateway)
	return binder, tokenbroker.New(tokenbroker.Config{
		Workspaces: binder, Garam: garam, Log: slog.Default().With("component", "token-broker"),
	})
}

// brokerPlatform is the tokenbroker.Platform over the account, which
// shares no code with the gateway's side (ADR-0202).
type brokerPlatform struct {
	account appPlatform
}

var _ tokenbroker.Platform = brokerPlatform{}

func (b brokerPlatform) ConnectionToken(ctx context.Context, acting registeredbot.Acting, connection string) (tokenbroker.Token, error) {
	t, err := b.account.ConnectionToken(ctx, acting, connection)
	if refused, ok := errors.AsType[*account.TokenRefusal](err); ok {
		return tokenbroker.Token{}, &tokenbroker.Refusal{Status: refused.Status}
	}
	if err != nil {
		return tokenbroker.Token{}, err
	}
	return tokenbroker.Token{AccessToken: t.AccessToken, ExpiresAt: t.ExpiresAt, Hosts: t.Hosts,
		Header: tokenbroker.Header{Name: t.HeaderName, Scheme: t.HeaderScheme}}, nil
}

func (b brokerPlatform) Connections(ctx context.Context, organization string) ([]tokenbroker.Connection, error) {
	all, err := b.account.AppConnections(ctx, organization)
	if err != nil {
		return nil, err
	}
	out := make([]tokenbroker.Connection, 0, len(all))
	for _, c := range all {
		out = append(out, tokenbroker.Connection{Name: c.Name, AllBots: c.AllBots, Bots: c.Bots, Hosts: c.Hosts})
	}
	return out, nil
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
