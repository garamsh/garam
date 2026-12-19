package tokenbroker

import (
	"context"
	"errors"
	"fmt"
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

// Binder binds to each active registered bot whose credential this PC
// holds the app connections its organization's allow lists grant it
// (ADR-0346 decision 5), and names the bot of a workspace's Sandbox for
// the broker.
type Binder struct {
	registrations Registrations
	platform      Platform
	gateway       Gateway

	mu   sync.Mutex
	apps []egress.App
}

var _ Workspaces = (*Binder)(nil)

// NewBinder returns the Binder over its parts.
func NewBinder(registrations Registrations, platform Platform, gateway Gateway) *Binder {
	return &Binder{registrations: registrations, platform: platform, gateway: gateway}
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
	for _, r := range regs {
		if r.State != registeredbot.StateActive || !r.Credentialed || r.Bot == "" {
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
	var apps []egress.App
	var failed []error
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
			apps = append(apps, granted(r, conns)...)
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
func granted(r registeredbot.Registration, conns []Connection) []egress.App {
	self := grn.New(r.Organization, "bot", r.Slug).String()
	var apps []egress.App
	for _, c := range conns {
		if len(c.Hosts) == 0 || !c.AllBots && !slices.Contains(c.Bots, self) {
			continue
		}
		apps = append(apps, egress.App{Bot: r.Bot, Registration: r.ID, Organization: r.Organization,
			Connection: c.Name, Hosts: slices.Clone(c.Hosts)})
	}
	return apps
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

// ActingFor implements Workspaces: the active registration whose id is
// uid and whose bot's workspace id is sandboxName, as this PC's records
// hold it, and the credential its bot acts with. A registration whose
// credential this PC lost is none.
func (b *Binder) ActingFor(ctx context.Context, sandboxName, uid string) (registeredbot.Acting, bool, error) {
	regs, err := b.registrations.List(ctx)
	if err != nil {
		return registeredbot.Acting{}, false, err
	}
	i := slices.IndexFunc(regs, func(r registeredbot.Registration) bool {
		return r.ID == uid && r.State == registeredbot.StateActive && r.Bot != "" && egresssocket.ID(r.Bot) == sandboxName
	})
	if i < 0 {
		return registeredbot.Acting{}, false, nil
	}
	acting, err := b.registrations.Acting(ctx, regs[i].Bot)
	switch {
	case errors.Is(err, registeredbot.ErrNotRegistered), errors.Is(err, registeredbot.ErrNoCredential):
		return registeredbot.Acting{}, false, nil
	case err != nil:
		return registeredbot.Acting{}, false, err
	}
	return acting, true, nil
}
