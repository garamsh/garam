// Package daemon declares the hub's bots at the PC's daemon.
package daemon

import (
	"context"
	"errors"
	"fmt"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// Bots is the participant.Bots over the PC's own place.
type Bots struct {
	client *place.Client
}

var _ participant.Bots = (*Bots)(nil)

// New returns the Bots over client.
func New(client *place.Client) *Bots {
	return &Bots{client: client}
}

// Declare implements participant.Bots.
func (b *Bots) Declare(ctx context.Context, d participant.Declaration) error {
	settings := place.Settings{
		Definition: place.Definition{Role: d.Role, Instructions: d.Instructions, Harness: d.Harness},
		Environment: place.Environment{
			Internet: d.Internet,
			Files:    declared.LifetimeBot,
			Size:     d.Size,
		},
	}
	if d.SessionFiles {
		settings.Environment.Files = declared.LifetimeSession
	}
	if settings.Environment.Size == "" {
		settings.Environment.Size = place.StandardClass
	}
	_, err := b.client.CreateBot(ctx, d.Name, settings)
	if errors.Is(err, place.ErrExists) {
		return fmt.Errorf("%w: %w", participant.ErrTaken, err)
	}
	return err
}
