// Package app is what the page may call: the core's bound services.
// A service returns what the page shows and nothing the core holds,
// so no token, socket path or address of garam crosses to the page
// (ADR-0202 decision 2).
package app

import (
	"context"
	"errors"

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

// StopAnswer is what a stop that failed in no other way came to.
type StopAnswer struct {
	// AfterCurrentUnsupported says the daemon is too old to wait for
	// the current task, so the Bot was not asked to stop.
	AfterCurrentUnsupported bool `json:"afterCurrentUnsupported"`
}

// Stop stops the Bot name: after its current task, unless mode is now.
func (s *PlaceService) Stop(ctx context.Context, name string, mode place.StopMode) (StopAnswer, error) {
	_, err := s.client.Stop(ctx, name, mode)
	if mode != place.StopNow && errors.Is(err, place.ErrUnsupported) {
		return StopAnswer{AfterCurrentUnsupported: true}, nil
	}
	return StopAnswer{}, err
}

// Start starts the Bot name, cancelling a pending stop.
func (s *PlaceService) Start(ctx context.Context, name string) error {
	_, err := s.client.Start(ctx, name)
	return err
}

// Restart stops the Bot name at once and starts it again.
func (s *PlaceService) Restart(ctx context.Context, name string) error {
	return s.client.Restart(ctx, name)
}
