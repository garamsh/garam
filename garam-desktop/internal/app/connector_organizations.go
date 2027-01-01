package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// connectionNamer is garam as it names an organization's connections.
// account.RegisteredBots is it.
type connectionNamer interface {
	ConnectionNames(ctx context.Context, organization string) ([]string, error)
}

// connectorOrganizations is the connectors.Organizations of the bots
// registered from this PC.
type connectorOrganizations struct {
	registrations orgpolicy.Registered
	platform      registeredbot.Platform
}

var _ connectors.Organizations = connectorOrganizations{}

// Registered implements connectors.Organizations.
func (o connectorOrganizations) Registered(ctx context.Context, bot string) (bool, error) {
	_, _, ok, err := o.registrations.Registration(ctx, bot)
	return ok, err
}

// ConnectionNames implements connectors.Organizations.
func (o connectorOrganizations) ConnectionNames(ctx context.Context, bot string) ([]string, error) {
	organization, _, ok, err := o.registrations.Registration(ctx, bot)
	if err != nil {
		return nil, err
	}
	namer, signedIn := o.platform.(connectionNamer)
	if !ok || !signedIn {
		return nil, errorx.New(errorx.KindUnavailable, "the organization's connections cannot be read now")
	}
	return namer.ConnectionNames(ctx, organization)
}
