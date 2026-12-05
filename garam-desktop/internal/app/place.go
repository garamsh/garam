// Package app is what the page may call: the core's bound services.
// A service returns what the page shows and nothing the core holds,
// so no token, socket path or address of garam crosses to the page
// (ADR-0202 decision 2).
package app

import (
	"context"
	"errors"
	"os/user"
	"time"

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

// listWait is how long the daemon has to answer a list before its
// socket counts as not answering.
const listWait = 5 * time.Second

// ListingState says what reading the place came to.
type ListingState string

// The states of a Listing.
const (
	ListingRead        ListingState = "read"
	ListingDown        ListingState = "down"
	ListingNotAdmitted ListingState = "notAdmitted"
	ListingUnsupported ListingState = "unsupported"
)

// Listing is the place's Bots, or why there is no list of them.
type Listing struct {
	State ListingState `json:"state"`
	// Bots are set where State is read, sorted by name.
	Bots []place.Bot `json:"bots"`
	// Detail is the core's error, where State is not read.
	Detail string `json:"detail"`
	// User is the account to admit, where State is notAdmitted.
	User string `json:"user"`
	// DaemonOlder says the daemon, not the app, is behind, where State
	// is unsupported.
	DaemonOlder bool `json:"daemonOlder"`
}

// Bots lists the Bots of the place. A daemon that is down, refuses this
// account or serves no release the app speaks is an answer, which the
// page reads; any other failure is an error.
func (s *PlaceService) Bots(ctx context.Context) (Listing, error) {
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	bots, err := s.client.Bots(ctx)
	if err == nil {
		return Listing{State: ListingRead, Bots: bots}, nil
	}
	listing := Listing{Bots: []place.Bot{}, Detail: err.Error()}
	switch {
	case errors.Is(err, place.ErrNotAdmitted):
		account, userErr := user.Current()
		if userErr != nil {
			return Listing{}, errors.Join(err, userErr)
		}
		listing.State, listing.User = ListingNotAdmitted, account.Username
	case errors.Is(err, place.ErrUnreachable):
		listing.State = ListingDown
	case errors.Is(err, place.ErrUnsupported):
		listing.State = ListingUnsupported
		listing.DaemonOlder = errors.Is(err, place.ErrDaemonOlder)
	default:
		return Listing{}, err
	}
	return listing, nil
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
