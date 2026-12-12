package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// EgressPlace is what narrowing a bot's declared egress asks of the
// place.
type EgressPlace interface {
	Describe(ctx context.Context, name string) (place.Described, error)
	NarrowEgress(ctx context.Context, name string, denied []string) error
}

var _ EgressPlace = (*place.Client)(nil)

// EgressNarrower has the place declare, for each registered bot, the
// hosts its owner declared that its organization does not deny, so the
// daemon's workspace reaches no more (bot ADR 0083). A personal bot is
// not asked about.
type EgressNarrower struct {
	registered registeredbot.Service
	decisions  orgpolicy.Service
	place      EgressPlace
}

// NewEgressNarrower returns the narrower over the registrations, the
// organizations' decisions and the place.
func NewEgressNarrower(registered registeredbot.Service, decisions orgpolicy.Service, p EgressPlace) *EgressNarrower {
	return &EgressNarrower{registered: registered, decisions: decisions, place: p}
}

// Narrow reads each active registered bot's declared hosts and has the
// place declare those the organization allows. A host the organization
// denies, or has no decision on that stands (it cannot be reached and
// none was kept), is left out until it is allowed. One bot's failure
// does not stop the others.
func (n *EgressNarrower) Narrow(ctx context.Context) error {
	all, err := n.registered.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.State != registeredbot.StateActive || r.Bot == "" {
			continue
		}
		if err := n.narrow(ctx, r.Bot); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("narrow the egress of %q", r.Name)))
		}
	}
	return failed
}

func (n *EgressNarrower) narrow(ctx context.Context, bot string) error {
	described, err := n.place.Describe(ctx, bot)
	if errors.Is(err, place.ErrNotFound) {
		// The place holds no such bot yet.
		return nil
	}
	if err != nil {
		return err
	}
	hosts := described.Settings.Environment.Internet
	checks := make([]orgpolicy.Check, len(hosts))
	for i, h := range hosts {
		checks[i] = orgpolicy.Check{Action: orgpolicy.SiteReach, Target: h}
	}
	view, err := n.decisions.View(ctx, bot, checks)
	if err != nil {
		return err
	}
	var denied []string
	for _, o := range view.Organizations {
		for _, v := range o.Decisions {
			if !v.Allow {
				denied = append(denied, v.Target)
			}
		}
	}
	return n.place.NarrowEgress(ctx, bot, denied)
}
