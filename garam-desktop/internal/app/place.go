// Package app is what the page may call: the core's bound services.
// A service returns what the page shows and nothing the core holds,
// so no token, socket path or address of garam crosses to the page
// (ADR-0202 decision 2).
package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// PlaceService is the PC's own place, reached through interface 12.
type PlaceService struct {
	client *place.Client
}

// NewPlaceService returns the service over client.
func NewPlaceService(client *place.Client) *PlaceService {
	return &PlaceService{client: client}
}

// Bots lists the Bots of the place, sorted by name.
func (s *PlaceService) Bots(ctx context.Context) ([]place.Bot, error) {
	return s.client.Bots(ctx)
}

// Stop stops the Bot name: after its current task, unless mode is now.
func (s *PlaceService) Stop(ctx context.Context, name string, mode place.StopMode) (place.Bot, error) {
	return s.client.Stop(ctx, name, mode)
}

// Start starts the Bot name, cancelling a pending stop.
func (s *PlaceService) Start(ctx context.Context, name string) (place.Bot, error) {
	return s.client.Start(ctx, name)
}
