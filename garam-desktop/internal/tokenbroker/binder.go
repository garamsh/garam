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
// a registered bot's credential, and the organization's connections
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

// PersonalBots answers this PC's personal bots.
type PersonalBots interface {
	PersonalBots(ctx context.Context) ([]PersonalBot, error)
}

// PersonalOrganization is the scope of a personal bot's GRN, and what
// the gateway's secret of its services is named under.
const PersonalOrganization = "root"

// Binder binds to each active registered bot whose credential this PC
// holds the app connections its organization's allow lists grant it
// (ADR-0346 decision 5), binds to every bot of this PC, registered or
// personal, the services the desktop exchanges for itself, and names
// the bot of a workspace's Sandbox for the broker.
type Binder struct {
	registrations Registrations
	platform      Platform
	gateway       Gateway
	services      map[string]Service
	personal      PersonalBots

	mu   sync.Mutex
	apps []egress.App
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
		if !r.Credentialed {
			continue
		}
		if _, ok := byOrg[r.Organization]; !ok {
			orgs = append(orgs, r.Organization)
		}
		byOrg[r.Organization] = append(byOrg[r.Organization], r)
	}
	b.mu.Lock()
	before := slices.Clone(b.apps)
	b.mu.Unlock()
	var failed []error
	if b.personal != nil {
		personal, err := b.personal.PersonalBots(ctx)
		if err != nil {
			failed = append(failed, fmt.Errorf("read the personal bots: %w", err))
			apps = append(apps, kept(before, personalBound(before))...)
		}
		for _, p := range personal {
			apps = append(apps, b.serviceApps(p.Bot, p.GRN, PersonalOrganization)...)
		}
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
	b.mu.Unlock()
	return errors.Join(failed...)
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
			Connection: name, Hosts: slices.Clone(b.services[name].Hosts)})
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
// sandboxName, as this PC's records hold it, or the personal bot whose
// GRN is uid and whose workspace id is sandboxName.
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
			Acting: func(ctx context.Context) (registeredbot.Acting, bool, error) {
				acting, err := b.registrations.Acting(ctx, r.Bot)
				switch {
				case errors.Is(err, registeredbot.ErrNotRegistered), errors.Is(err, registeredbot.ErrNoCredential):
					return registeredbot.Acting{}, false, nil
				case err != nil:
					return registeredbot.Acting{}, false, err
				}
				return acting, true, nil
			},
		}, true, nil
	}
	if b.personal == nil {
		return Principal{}, false, nil
	}
	personal, err := b.personal.PersonalBots(ctx)
	if err != nil {
		return Principal{}, false, err
	}
	if j := slices.IndexFunc(personal, func(p PersonalBot) bool { return p.GRN == uid && egresssocket.ID(p.Bot) == sandboxName }); j >= 0 {
		return Principal{Bot: personal[j].GRN}, true, nil
	}
	return Principal{}, false, nil
}
