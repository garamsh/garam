package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// appPlatform is garam as the account reads an organization's app
// connections and asks for their tokens. account.RegisteredBots is it.
type appPlatform interface {
	ConnectionToken(ctx context.Context, acting registeredbot.Acting, connection string) (account.ConnectionToken, error)
	AppConnections(ctx context.Context, organization string) ([]account.AppConnection, error)
}

// botIdentity is garam as the broker exchanges for a bot and as this
// PC's personal bots are known to it. account.RegisteredBots is it.
type botIdentity interface {
	ExchangeForBot(ctx context.Context, bot string, proofJWK json.RawMessage, audience string, scope []string) (account.BotToken, error)
	PersonalBotGRN(ctx context.Context, name string) (string, error)
}

// localBots reads the bots of this PC's place. place.Client is it.
type localBots interface {
	Bots(ctx context.Context) ([]place.Bot, error)
}

var _ localBots = (*place.Client)(nil)

// appsOf is the binder of the bots' app connections and the gateway's
// token broker (ADR-0346), both nil where the PC runs no gateway or has
// no account to read the connections and ask for the tokens with. The
// services are the connections the broker exchanges for itself
// (ADR-0372) and are bound to every bot of the PC, the personal ones
// too.
func appsOf(platform registeredbot.Platform, registered registeredbot.Service, gateway *egress.Gateway, bots localBots, services map[string]tokenbroker.Service) (*tokenbroker.Binder, *tokenbroker.Broker) {
	p, ok := platform.(appPlatform)
	if !ok || gateway == nil {
		return nil, nil
	}
	garam := brokerPlatform{account: p}
	options := []tokenbroker.BinderOption{tokenbroker.WithServices(services)}
	config := tokenbroker.Config{Garam: garam, Services: services, Log: slog.Default().With("component", "token-broker")}
	if identity, ok := platform.(botIdentity); ok && len(services) > 0 {
		config.Delegation = delegation{account: identity}
		if bots != nil {
			options = append(options, tokenbroker.WithPersonalBots(personalBots{bots: bots, registered: registered, account: identity}))
		}
	}
	binder := tokenbroker.NewBinder(registered, garam, gateway, options...)
	config.Workspaces = binder
	return binder, tokenbroker.New(config)
}

// delegation is the tokenbroker.Delegator over the account.
type delegation struct {
	account botIdentity
}

var _ tokenbroker.Delegator = delegation{}

func (d delegation) Exchange(ctx context.Context, bot string, proofJWK json.RawMessage, audience string, scope []string) (tokenbroker.Delegated, error) {
	t, err := d.account.ExchangeForBot(ctx, bot, proofJWK, audience, scope)
	if refused, ok := errors.AsType[*account.ExchangeRefusal](err); ok {
		return tokenbroker.Delegated{}, &tokenbroker.Refusal{Status: refused.Status, Code: refused.Code}
	}
	if err != nil {
		return tokenbroker.Delegated{}, err
	}
	return tokenbroker.Delegated{AccessToken: t.AccessToken, TokenType: t.TokenType, ExpiresIn: t.ExpiresIn}, nil
}

// personalBots are the bots of this PC's place that no registration
// made, each by the GRN garam holds it by: the bot's name is the
// personal bot's, so garam's record is the only one.
type personalBots struct {
	bots       localBots
	registered registeredbot.Service
	account    botIdentity
}

var _ tokenbroker.PersonalBots = personalBots{}

func (p personalBots) PersonalBots(ctx context.Context) ([]tokenbroker.PersonalBot, error) {
	regs, err := p.registered.List(ctx)
	if err != nil {
		return nil, err
	}
	local, err := p.bots.Bots(ctx)
	if err != nil {
		return nil, err
	}
	var out []tokenbroker.PersonalBot
	for _, b := range local {
		// A bot garam applied belongs to an organization's cluster, and one a
		// registration made to the organization.
		if b.Garam != nil || slices.ContainsFunc(regs, func(r registeredbot.Registration) bool { return r.Bot == b.Name }) {
			continue
		}
		id, err := p.account.PersonalBotGRN(ctx, b.Name)
		if err != nil {
			return nil, err
		}
		out = append(out, tokenbroker.PersonalBot{Bot: b.Name, GRN: id})
	}
	return out, nil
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
