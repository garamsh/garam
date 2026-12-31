package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// requestOwners is the outside.Owners over the hub's parts. errands is
// nil on a PC with no account, which no request from outside reaches.
type requestOwners struct {
	engines
	bots    registeredBots
	errands *errand.Service
	// unisolated is nil where the PC has no seats, where no bot runs so.
	unisolated func(ctx context.Context, bot string) (bool, error)
}

var _ outside.Owners = requestOwners{}

// Registered implements outside.Owners.
func (o requestOwners) Registered(ctx context.Context, bot string) (bool, error) {
	return o.bots.Registered(ctx, bot)
}

// Unisolated implements outside.Owners.
func (o requestOwners) Unisolated(ctx context.Context, bot string) (bool, error) {
	if o.unisolated == nil {
		return false, nil
	}
	return o.unisolated(ctx, bot)
}

// GivenKey implements outside.Owners.
func (o requestOwners) GivenKey(ctx context.Context, bot string) (bool, error) {
	_, allowed, err := o.key(ctx, bot)
	if err != nil || allowed == "" {
		return false, err
	}
	subscription, err := o.DeclaresSubscription(ctx, bot)
	return !subscription, err
}

// Unable implements outside.Owners.
func (o requestOwners) Unable(ctx context.Context, bot string) (errand.Reason, error) {
	if o.errands == nil {
		return "", errors.New("no account is signed in")
	}
	return o.errands.Unable(ctx, bot)
}

// sweepRetry is how long the sweep waits for a daemon that is not up.
const sweepRetry = 30 * time.Second

// sweepRequests removes the confined Bots an earlier run left, once the
// daemon answers.
func sweepRequests(ctx context.Context, requests *outside.Service, sleep place.Sleep) {
	for {
		err := requests.Sweep(ctx)
		if err == nil || ctx.Err() != nil {
			return
		}
		slog.DebugContext(ctx, "the confined Bots of an earlier run are not all removed yet", "error", err)
		if sleep(ctx, sweepRetry) != nil {
			return
		}
	}
}
