package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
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
	DeclarePersonalBot(ctx context.Context, name string, shown account.Shown) (string, error)
	PersonalBots(ctx context.Context) ([]account.PersonalBot, error)
	PersonalBotRecords(ctx context.Context) ([]account.PersonalBot, error)
	ReadsNoPC() bool
	DeletePersonalBot(ctx context.Context, grn string) error
	OtherPCBots(ctx context.Context) ([]account.PersonalBot, error)
	DeleteOtherPCBot(ctx context.Context, grn string) error
	SwitchPersonalBot(ctx context.Context, grn string, on bool) (account.PersonalBot, error)
}

// localBots reads the bots of this PC's place. place.Client is it.
type localBots interface {
	Bots(ctx context.Context) ([]place.Bot, error)
}

var _ localBots = (*place.Client)(nil)

// LinuxBots are the bots of a PC whose bots work in garam's Linux: none
// once Gone says that no Linux is there, with no daemon to ask. So what
// is pending of deleted bots is taken up after all of it was removed.
type LinuxBots struct {
	Daemon localBots
	Gone   func() bool
}

// Bots answers the daemon's.
func (l LinuxBots) Bots(ctx context.Context) ([]place.Bot, error) {
	if l.Gone() {
		return nil, nil
	}
	return l.Daemon.Bots(ctx)
}

// typedNames reads the names the person gave the bots of this PC and
// the looks they are drawn with, which the hub keeps by the ID the
// place knows a bot by. participant.Service is it.
type typedNames interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// appsOf is the binder of the bots' app connections and the gateway's
// token broker (ADR-0346), both nil where the PC runs no gateway or has
// no account to read the connections and ask for the tokens with. The
// services are the connections the broker exchanges for itself
// (ADR-0372) and are bound to every bot of the PC, the personal ones
// too.
func appsOf(platform registeredbot.Platform, registered registeredbot.Service, gateway followingGateway, bots localBots, names typedNames, services map[string]tokenbroker.Service, removed *PersonalRemovals, inHand func(ctx context.Context, bot string) (context.Context, error)) (*tokenbroker.Binder, *tokenbroker.Broker) {
	p, ok := platform.(appPlatform)
	if !ok || gateway == nil {
		return nil, nil
	}
	garam := brokerPlatform{account: p}
	options := []tokenbroker.BinderOption{tokenbroker.WithServices(services), tokenbroker.WithRuns(inHand)}
	config := tokenbroker.Config{Garam: garam, Services: services, Log: slog.Default().With("component", "token-broker")}
	if identity, ok := platform.(botIdentity); ok && len(services) > 0 {
		config.Delegation = delegation{account: identity}
		if bots != nil {
			options = append(options, tokenbroker.WithPersonalBots(personalBots{bots: bots, typed: names, registered: registered, account: identity, log: config.Log, removed: removed}))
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
	typed      typedNames
	registered registeredbot.Service
	account    botIdentity
	log        *slog.Logger
	// removed are the deleted bots whose record garam still holds: a
	// bot of the same name is none of theirs to bind or declare. It
	// also keeps what garam last took of each record.
	removed *PersonalRemovals
}

var _ tokenbroker.PersonalBots = personalBots{}

// names are the local bots that are personal: not one garam applied,
// which belongs to an organization's cluster, and not one a
// registration made, which belongs to the organization.
func (p personalBots) names(ctx context.Context) ([]string, error) {
	regs, err := p.registered.List(ctx)
	if err != nil {
		return nil, err
	}
	local, err := p.bots.Bots(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, b := range local {
		if b.Garam != nil || slices.ContainsFunc(regs, func(r registeredbot.Registration) bool { return r.Bot == b.Name }) {
			continue
		}
		names = append(names, b.Name)
	}
	return names, nil
}

// held answers the personal bots garam holds for this PC, by name.
func (p personalBots) held(ctx context.Context) (map[string]account.PersonalBot, error) {
	bots, err := p.account.PersonalBots(ctx)
	if err != nil {
		return nil, err
	}
	held := make(map[string]account.PersonalBot, len(bots))
	for _, b := range bots {
		held[b.Name] = b
	}
	return held, nil
}

// Declare has garam hold each personal bot it holds none for on this
// PC, names this PC on a record that names none, unless garam is one
// that reads no PC, and declares again a record that does not show the
// name the person gave the bot, the look it is drawn with or what it
// runs on. What garam
// took last is not sent again, since a garam that keeps no name or no
// look answers every record without one. One bot that cannot be declared
// leaves the others declared; the error names each.
func (p personalBots) Declare(ctx context.Context) error {
	names, err := p.names(ctx)
	if err != nil {
		return err
	}
	held, err := p.held(ctx)
	if err != nil {
		return err
	}
	looks, err := p.shownByID(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, name := range names {
		record, ok := held[name]
		if (ok && record.PC == "" && p.account.ReadsNoPC()) || p.removed.holds(name) {
			continue
		}
		shown := looks.of(name)
		changed := record.PC != "" && (record.DisplayName != account.DisplayName(shown.Typed) || record.Look != shown.Look || record.AI != shown.AI)
		if record.PC != "" && (!changed || p.removed.tookLast(name, record.GRN, shown)) {
			continue
		}
		if _, err := p.send(ctx, name, shown); err != nil {
			failed = append(failed, fmt.Errorf("declare the personal bot %q: %w", name, err))
		}
	}
	return errors.Join(failed...)
}

// send declares the bot name as shown, and keeps that garam took it.
// One that failed may have been taken all the same, its answer alone
// lost, so what garam took last is then not known.
func (p personalBots) send(ctx context.Context, name string, shown account.Shown) (string, error) {
	grn, err := p.account.DeclarePersonalBot(ctx, name, shown)
	if err != nil {
		p.removed.tookUnknown(name)
		return "", err
	}
	p.removed.took(name, grn, shown)
	return grn, nil
}

// shownBots is what people see of the bots of the hub, by the ID of
// each.
type shownBots map[string]account.Shown

// of is what people see of the bot id. One the hub does not hold has no
// typed name, and is drawn as its ID has it.
func (s shownBots) of(id string) account.Shown {
	if shown, ok := s[id]; ok {
		return shown
	}
	return account.Shown{Look: account.Look(participant.DrawnAs(id, ""))}
}

func (p personalBots) shownByID(ctx context.Context) (shownBots, error) {
	all, err := p.typed.List(ctx)
	if err != nil {
		return nil, err
	}
	shown := make(shownBots, len(all))
	for _, one := range all {
		shown[one.ID] = account.Shown{Typed: one.Name, Look: account.Look(participant.DrawnAs(one.ID, one.Look))}
	}
	local, err := p.bots.Bots(ctx)
	if err != nil {
		return nil, err
	}
	for _, b := range local {
		one := shown.of(b.Name)
		one.AI = account.PersonalAI{Engine: b.Harness, Model: b.Model}
		shown[b.Name] = one
	}
	return shown, nil
}

// declare has garam hold the personal bot name, with the name the person
// gave it, the look it is drawn with and what it runs on, and answers
// its GRN. Where the hub is not read, nothing is declared: a declaration
// without them would remove those garam holds.
func (p personalBots) declare(ctx context.Context, name string) (string, error) {
	looks, err := p.shownByID(ctx)
	if err != nil {
		return "", err
	}
	return p.send(ctx, name, looks.of(name))
}

// PersonalBots reads the personal bots garam holds a GRN for, and
// declares none. A bot whose GRN another local bot has too is left out
// and logged: two bots are never one principal.
func (p personalBots) PersonalBots(ctx context.Context) ([]tokenbroker.PersonalBot, error) {
	names, err := p.names(ctx)
	if err != nil {
		return nil, err
	}
	held, err := p.held(ctx)
	if err != nil {
		return nil, err
	}
	owners := map[string][]string{}
	for _, name := range names {
		if b, ok := held[name]; ok && !p.removed.holds(name) {
			owners[b.GRN] = append(owners[b.GRN], name)
		}
	}
	var out []tokenbroker.PersonalBot
	for _, name := range names {
		record, ok := held[name]
		if !ok || p.removed.holds(name) {
			continue
		}
		id := record.GRN
		if len(owners[id]) > 1 {
			p.log.Error("a personal bot is left out: another local bot has the same GRN", "bot", name, "grn", id, "others", len(owners[id])-1)
			continue
		}
		out = append(out, tokenbroker.PersonalBot{Bot: name, GRN: id})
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
		Header: tokenbroker.Header{Name: t.HeaderName, Scheme: t.HeaderScheme}, UserAgentComment: t.UserAgentComment, TokenType: t.Kind}, nil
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
