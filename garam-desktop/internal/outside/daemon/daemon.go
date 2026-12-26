// Package daemon makes the confined Bots of requests from outside at
// the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	erranddaemon "github.com/garamsh/garam/garam-desktop/internal/errand/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Place is the outside.Place over the PC's own place.
type Place struct{ client *place.Client }

var _ outside.Place = (*Place)(nil)

// New returns the Place over client.
func New(client *place.Client) *Place { return &Place{client: client} }

// Declare implements outside.Place. The Bot is who the owner's bot is,
// confined as an errand's is, told outside.Rules and nothing of an
// errand's.
func (p *Place) Declare(ctx context.Context, name, bot string, tools []bottool.Tool) error {
	persona, err := erranddaemon.New(p.client).Persona(ctx, bot)
	if err != nil {
		return err
	}
	instructions := strings.TrimSpace(persona.Instructions + "\n\n" + outside.Rules)
	if err := p.client.DeclareErrand(ctx, name, bot, persona.Soul, instructions, declared.AuthAPIKey); err != nil {
		return err
	}
	list := v1alpha1.ToolList{}
	for _, t := range tools {
		list.Tools = append(list.Tools, v1alpha1.Tool{
			Name: t.Name, Description: t.Description, InputSchema: t.Schema, Annotations: t.Annotations,
		})
	}
	return p.client.PutTools(ctx, name, place.HubEntry, list)
}

// RunsUnattended implements outside.Place.
func (p *Place) RunsUnattended(ctx context.Context, name string) (bool, error) {
	return p.client.RunsUnattended(ctx, name)
}

// Start implements outside.Place.
func (p *Place) Start(ctx context.Context, name string) error {
	_, err := p.client.Start(ctx, name)
	return err
}

// Remove implements outside.Place.
func (p *Place) Remove(ctx context.Context, name string) error {
	if _, err := p.client.StopErrand(ctx, name); err != nil && !errors.Is(err, place.ErrNotFound) {
		return err
	}
	return p.client.DeleteErrandBot(ctx, name)
}
