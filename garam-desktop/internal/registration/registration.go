// Package registration connects this PC to garam: the one place the
// app's two paths meet (ADR-0202 decision 4). It asks package account
// for a new place's one-time token and hands it to the daemon through
// package place, holding it in memory only, for that call.
package registration

import (
	"context"
	"os"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// controller names the connector that claims the token (ADR-0196).
const controller = "garam"

// Connection is a PC's place as created and the handover of its token
// as the daemon first held it.
type Connection struct {
	Place        account.Place      `json:"place"`
	Registration place.Registration `json:"registration"`
}

// Connector registers this PC.
type Connector struct {
	account  *account.Client
	place    *place.Client
	hostname func() (string, error)
}

// New returns a Connector over the two paths.
func New(a *account.Client, p *place.Client) *Connector {
	return &Connector{account: a, place: p, hostname: os.Hostname}
}

// Orgs lists the organizations the person may connect this PC to.
func (c *Connector) Orgs(ctx context.Context) ([]account.Org, error) {
	return c.account.HostOrgs(ctx)
}

// DefaultName is the PC's host name.
func (c *Connector) DefaultName() (string, error) {
	host, err := c.hostname()
	if err != nil {
		return "", errorx.WrapWithCode(err, "registration.host_name", "read the host name", nil)
	}
	return host, nil
}

// Connect creates a place for this PC in org, named name or else by
// the PC's host name, and hands its token to the daemon. The daemon is
// checked first, so one that is down or unsupported creates nothing.
// A failure after the place is created leaves its record in org.
func (c *Connector) Connect(ctx context.Context, org, name string) (Connection, error) {
	if err := c.place.Check(ctx); err != nil {
		return Connection{}, err
	}
	if name == "" {
		host, err := c.DefaultName()
		if err != nil {
			return Connection{}, err
		}
		name = host
	}
	created, err := c.account.CreatePlace(ctx, org, name)
	if err != nil {
		return Connection{}, err
	}
	held, err := c.place.Register(ctx, controller, created.Token)
	if err != nil {
		return Connection{}, errorx.WrapWithCode(err, "registration.token_not_delivered",
			"the place "+created.Place.Name+" was created, but its token did not reach the daemon",
			map[string]string{"name": created.Place.Name}, errorx.KindUnavailable)
	}
	return Connection{Place: created.Place, Registration: held}, nil
}

// Connected says whether the daemon holds this PC's controller
// binding. The daemon keeps a binding across a restart where a
// registration is dropped (REG-6), so this answers after the app or the
// daemon restarts.
func (c *Connector) Connected(ctx context.Context) (bool, error) {
	return c.place.HasBinding(ctx, controller)
}

// Progress reads how far the registration id has come, as the daemon
// holds it and the connector reported it.
func (c *Connector) Progress(ctx context.Context, id string) (place.Registration, error) {
	return c.place.Registration(ctx, id)
}
