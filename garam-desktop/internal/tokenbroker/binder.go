package tokenbroker

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// Connection is one of an organization's app connections as its member
// reads it: its name, its allow list and the hosts of its provider.
// It carries no token.
type Connection struct {
	Name string
	// AllBots allows every bot of the organization, and Bots otherwise
	// the bots of those GRNs.
	AllBots bool
	Bots    []string
	// Hosts are the provider's hosts, empty where the deployment names
	// no such provider.
	Hosts []string
}

// Platform is garam as the broker and the binder ask it: the token with
// a registered bot's delegated token, and the organization's connections
// with the owner's session.
type Platform interface {
	Garam
	Connections(ctx context.Context, organization string) ([]Connection, error)
}

// Registrations are this PC's registered bots. registeredbot.Service is
// it.
type Registrations interface {
	List(ctx context.Context) ([]registeredbot.Registration, error)
	Acting(ctx context.Context, bot string) (registeredbot.Acting, error)
}

// Gateway takes the apps the binder binds. egress.Gateway is it.
type Gateway interface {
	SetApps(ctx context.Context, apps []egress.App) error
}

// PersonalBot is a bot of the owner's that no organization holds: the
// local bot, and the GRN garam holds it by under root.
type PersonalBot struct {
	Bot string
	GRN string
}

// PersonalBots are this PC's personal bots. Declare has garam hold a
// GRN for each that it holds none for, and may fail for some and not
// others, the error saying which; PersonalBots only reads, and declares
// nothing.
type PersonalBots interface {
	Declare(ctx context.Context) error
	PersonalBots(ctx context.Context) ([]PersonalBot, error)
}

// PersonalOrganization is the scope of a personal bot's GRN, and what
// the gateway's secret of its services is named under.
const PersonalOrganization = "root"

// Binder binds to each active registered bot the app connections its organization's allow lists grant it
// (ADR-0346 decision 5), binds to every bot of this PC, registered or
// personal, the services the desktop exchanges for itself, and names
// the bot of a workspace's Sandbox for the broker.
type Binder struct {
	registrations Registrations
	platform      Platform
	gateway       Gateway
	services      map[string]Service
	personal      PersonalBots
	inHand        func(ctx context.Context, bot string) (context.Context, error)

	mu   sync.Mutex
	apps []egress.App
	// known are the personal bots of the last Bind that read them, which
	// PrincipalFor answers from: a token request reads no list.
	known []PersonalBot
}

var _ Workspaces = (*Binder)(nil)

// BinderOption adds to what a Binder binds.
type BinderOption func(*Binder)

// WithServices binds each of services, by name, to every bot.
func WithServices(services map[string]Service) BinderOption {
	return func(b *Binder) { b.services = services }
}

// WithPersonalBots binds the services to the personal bots too.
func WithPersonalBots(personal PersonalBots) BinderOption {
	return func(b *Binder) { b.personal = personal }
}

// WithRuns has the tokens of a registered bot name the run it is at:
// inHand answers ctx naming it, and ctx itself of a bot at none.
func WithRuns(inHand func(ctx context.Context, bot string) (context.Context, error)) BinderOption {
	return func(b *Binder) { b.inHand = inHand }
}

// NewBinder returns the Binder over its parts.
func NewBinder(registrations Registrations, platform Platform, gateway Gateway, options ...BinderOption) *Binder {
	b := &Binder{registrations: registrations, platform: platform, gateway: gateway}
	for _, option := range options {
		option(b)
	}
	return b
}

// Bind reads each organization's connections and gives the gateway
// every registered bot's apps. An organization whose connections the
// owner may not read, or may not read signed out, is bound nothing; one
// garam did not answer for keeps the apps it had for the bots still
// bound. The error says which organization failed; garam decides every
// token whatever is bound.
func (b *Binder) Bind(ctx context.Context) error {
	regs, err := b.registrations.List(ctx)
	if err != nil {
		return err
	}
	byOrg := map[string][]registeredbot.Registration{}
	var orgs []string
	var apps []egress.App
	for _, r := range regs {
		if r.State != registeredbot.StateActive || r.Bot == "" {
			continue
		}
		apps = append(apps, b.serviceApps(r.Bot, r.ID, r.Organization)...)
		if _, ok := byOrg[r.Organization]; !ok {
			orgs = append(orgs, r.Organization)
		}
		byOrg[r.Organization] = append(byOrg[r.Organization], r)
	}
	b.mu.Lock()
	before := slices.Clone(b.apps)
	b.mu.Unlock()
	var failed []error
	personal, personalRead := b.readPersonal(ctx, &failed)
	if b.personal != nil && !personalRead {
		apps = append(apps, kept(before, personalBound(before))...)
	}
	for _, p := range personal {
		apps = append(apps, b.serviceApps(p.Bot, p.GRN, PersonalOrganization)...)
	}
	for _, org := range orgs {
		conns, err := b.platform.Connections(ctx, org)
		if err != nil {
			failed = append(failed, fmt.Errorf("read the app connections of %s: %w", org, err))
			if errorx.IsKind(err, errorx.KindUnavailable) {
				apps = append(apps, kept(before, byOrg[org])...)
			}
			continue
		}
		for _, r := range byOrg[org] {
			apps = append(apps, b.granted(r, conns)...)
		}
	}
	if err := b.gateway.SetApps(ctx, apps); err != nil {
		return errors.Join(append(failed, err)...)
	}
	b.mu.Lock()
	b.apps = apps
	if personalRead {
		b.known = personal
	}
	b.mu.Unlock()
	return errors.Join(failed...)
}

// Unbind takes every app away from the gateway and forgets the bots
// bound, as a PC does that the person signed out of: nothing is bound
// for a bot until the next sign-in binds it. The bots are forgotten
// where the gateway could not be told too, so that no later binding
// keeps what was theirs.
func (b *Binder) Unbind(ctx context.Context) error {
	err := b.gateway.SetApps(ctx, nil)
	b.mu.Lock()
	b.apps = nil
	b.known = nil
	b.mu.Unlock()
	return err
}

// readPersonal declares the personal bots garam holds none for, then
// reads them, both within the time one request to garam is given. A bot
// that could not be declared is bound once it is; the others are bound
// now. A GRN that more than one bot holds is bound to none of them. It
// answers false where the list could not be read, which keeps what was
// known before.
func (b *Binder) readPersonal(ctx context.Context, failed *[]error) ([]PersonalBot, bool) {
	if b.personal == nil {
		return nil, true
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := b.personal.Declare(ctx); err != nil {
		*failed = append(*failed, fmt.Errorf("declare the personal bots: %w", err))
	}
	read, err := b.personal.PersonalBots(ctx)
	if err != nil {
		*failed = append(*failed, fmt.Errorf("read the personal bots: %w", err))
		return nil, false
	}
	return distinct(read), true
}

// distinct is bots without those that share a GRN, or a bot, with
// another: two local bots are never one principal, and neither of two
// that claim it is told from the other.
func distinct(bots []PersonalBot) []PersonalBot {
	var out []PersonalBot
	for i, p := range bots {
		if p.Bot == "" || p.GRN == "" {
			continue
		}
		if slices.ContainsFunc(bots[:i], func(o PersonalBot) bool { return o.GRN == p.GRN || o.Bot == p.Bot }) ||
			slices.ContainsFunc(bots[i+1:], func(o PersonalBot) bool { return o.GRN == p.GRN || o.Bot == p.Bot }) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// granted is the apps of r of conns: each connection whose allow list
// names r's bot, by the GRN the organization holds it by, or every bot,
// and whose provider has hosts.
func (b *Binder) granted(r registeredbot.Registration, conns []Connection) []egress.App {
	self := grn.New(r.Organization, "bot", r.Slug).String()
	var apps []egress.App
	for _, c := range conns {
		// A service of the desktop's own answers the connection of its name.
		if _, ok := b.services[c.Name]; ok || len(c.Hosts) == 0 || !c.AllBots && !slices.Contains(c.Bots, self) {
			continue
		}
		apps = append(apps, egress.App{Bot: r.Bot, Registration: r.ID, Organization: r.Organization,
			Connection: c.Name, Hosts: slices.Clone(c.Hosts)})
	}
	return apps
}

// serviceApps is the apps of the services for bot, whose workspace's
// Sandbox carries uid, in the order of the services' names.
func (b *Binder) serviceApps(bot, uid, organization string) []egress.App {
	var apps []egress.App
	for _, name := range slices.Sorted(maps.Keys(b.services)) {
		apps = append(apps, egress.App{Bot: bot, Registration: uid, Organization: organization,
			Connection: name, Hosts: slices.Clone(b.services[name].Hosts), OwnersHosts: true})
	}
	return apps
}

// personalBound is regs' stand-in for the personal bots' apps of before:
// the registrations' bots are the other owners of apps, so those of
// before that no active registration holds are the personal bots'.
func personalBound(before []egress.App) []registeredbot.Registration {
	var regs []registeredbot.Registration
	for _, a := range before {
		if a.Organization == PersonalOrganization {
			regs = append(regs, registeredbot.Registration{Bot: a.Bot, ID: a.Registration})
		}
	}
	return regs
}

// kept is the apps of before that are still regs'.
func kept(before []egress.App, regs []registeredbot.Registration) []egress.App {
	var apps []egress.App
	for _, a := range before {
		if slices.ContainsFunc(regs, func(r registeredbot.Registration) bool { return r.Bot == a.Bot && r.ID == a.Registration }) {
			apps = append(apps, a)
		}
	}
	return apps
}

// Of answers the apps bound to bot now.
func (b *Binder) Of(bot string) []egress.App {
	b.mu.Lock()
	defer b.mu.Unlock()
	var apps []egress.App
	for _, a := range b.apps {
		if a.Bot == bot {
			apps = append(apps, a)
		}
	}
	return apps
}

// PrincipalFor implements Workspaces: the bot of an active
// registration whose id is uid and whose bot's workspace id is
// sandboxName, as this PC's records hold it, or the personal bot of the
// last Bind whose GRN is uid and whose workspace id is sandboxName.
func (b *Binder) PrincipalFor(ctx context.Context, sandboxName, uid string) (Principal, bool, error) {
	regs, err := b.registrations.List(ctx)
	if err != nil {
		return Principal{}, false, err
	}
	i := slices.IndexFunc(regs, func(r registeredbot.Registration) bool {
		return r.ID == uid && r.State == registeredbot.StateActive && r.Bot != "" && egresssocket.ID(r.Bot) == sandboxName
	})
	if i >= 0 {
		r := regs[i]
		return Principal{
			Bot: grn.New(r.Organization, "bot", r.Slug).String(),
			InRun: func(ctx context.Context) (context.Context, error) {
				if b.inHand == nil {
					return ctx, nil
				}
				return b.inHand(ctx, r.Bot)
			},
			Acting: func(ctx context.Context) (registeredbot.Acting, bool, error) {
				acting, err := b.registrations.Acting(ctx, r.Bot)
				switch {
				case errors.Is(err, registeredbot.ErrNotRegistered):
					return registeredbot.Acting{}, false, nil
				case err != nil:
					return registeredbot.Acting{}, false, err
				}
				return acting, true, nil
			},
		}, true, nil
	}
	b.mu.Lock()
	personal := slices.Clone(b.known)
	b.mu.Unlock()
	if j := slices.IndexFunc(personal, func(p PersonalBot) bool { return p.GRN == uid && egresssocket.ID(p.Bot) == sandboxName }); j >= 0 {
		return Principal{Bot: personal[j].GRN}, true, nil
	}
	return Principal{}, false, nil
}
