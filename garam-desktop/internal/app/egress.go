package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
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
	ForbidToolCalls(ctx context.Context, name string, connectors []string) error
	// SidesOf answers the side Bots of the Bot bot, and NarrowSide takes
	// the hosts denied from one of them at once.
	SidesOf(ctx context.Context, bot string) ([]place.Side, error)
	NarrowSide(ctx context.Context, name string, denied []string) error
	// Halt stops the Bot at once, leaving a stopped one as it is.
	Halt(ctx context.Context, name string) error
	// Unnarrow has the Bot declare the hosts its owner declared, and
	// drops the record of the narrowing.
	Unnarrow(ctx context.Context, name string) error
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
//
// A bot whose registration ended has what is still narrowed or
// forbidden lifted: a narrowing that began before the end can finish
// after the end lifted it.
func (n *EgressNarrower) Narrow(ctx context.Context) error {
	all, err := n.registered.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.Bot == "" {
			continue
		}
		switch r.State {
		case registeredbot.StateActive:
			if err := n.narrow(ctx, r.Bot); err != nil {
				failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("narrow the egress of %q", r.Name)))
			}
		case registeredbot.StateEnded:
			if err := releaseEgress(ctx, n.place, r.Bot); err != nil {
				failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("lift the narrowing of %q", r.Name)))
			}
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
	// The decision on the screen's tool calls is a stop and not a setting, so it is declared first and at
	// once: it waits for no task, which the narrowing of the hosts below does.
	forbidden, err := n.forbidden(ctx, bot)
	if err != nil {
		return err
	}
	if err := n.place.ForbidToolCalls(ctx, bot, forbidden); err != nil {
		return err
	}
	refused := n.refused(ctx, bot, described)
	// The workers first: the bot's own narrowing waits for its task, and
	// a decision narrows theirs at once (ADR-0505 decision 21).
	return errors.Join(n.narrowWorkers(ctx, bot, refused), n.place.NarrowEgress(ctx, bot, refused))
}

// refused answers the hosts of described that bot is not to reach.
// Whatever keeps the decision from being read refuses every one, rather
// than leave the bot the ones it had.
func (n *EgressNarrower) refused(ctx context.Context, bot string, described place.Described) []string {
	hosts := checked(described)
	denied, err := n.denied(ctx, bot, hosts)
	if err != nil {
		slog.Warn("an organization's decision on a registered bot's hosts could not be read; none is declared", "error", err)
		return hosts
	}
	return denied
}

func (n *EgressNarrower) narrowWorkers(ctx context.Context, bot string, denied []string) error {
	sides, err := n.place.SidesOf(ctx, bot)
	if err != nil {
		return err
	}
	var failed error
	for _, s := range sides {
		if s.Kind == place.SideWorker {
			failed = errors.Join(failed, n.place.NarrowSide(ctx, s.Name, denied))
		}
	}
	return failed
}

// NarrowWorker narrows the side Bot side, just declared as a worker of
// bot, which may not have been narrowed yet: its own narrowing waits for
// the task it may be delegating in. A bot that is not registered is not
// asked about.
func (n *EgressNarrower) NarrowWorker(ctx context.Context, bot, side string) error {
	all, err := n.registered.List(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(r registeredbot.Registration) bool {
		return r.Bot == bot && r.State == registeredbot.StateActive
	}) {
		return nil
	}
	described, err := n.place.Describe(ctx, bot)
	if err != nil {
		return err
	}
	return n.place.NarrowSide(ctx, side, n.refused(ctx, bot, described))
}

// forbidden answers the connectors of the screen the organization forbids the bot. Whatever keeps the
// decision from being read forbids them, as it leaves the bot no declared host.
func (n *EgressNarrower) forbidden(ctx context.Context, bot string) ([]string, error) {
	view, err := n.decisions.View(ctx, bot, []orgpolicy.Check{{Action: orgpolicy.ToolCall, Target: v1alpha1.ScreenConnector}})
	if err != nil {
		slog.Warn("an organization's decision on a registered bot's screen could not be read; it is forbidden", "error", err)
		return []string{v1alpha1.ScreenConnector}, nil
	}
	for _, o := range view.Organizations {
		for _, v := range o.Decisions {
			if !v.Allow {
				return []string{v1alpha1.ScreenConnector}, nil
			}
		}
	}
	return nil, nil
}

// denied answers the hosts the organization denies of hosts.
func (n *EgressNarrower) denied(ctx context.Context, bot string, hosts []string) ([]string, error) {
	checks := make([]orgpolicy.Check, len(hosts))
	for i, h := range hosts {
		checks[i] = orgpolicy.Check{Action: orgpolicy.SiteReach, Target: h}
	}
	view, err := n.decisions.View(ctx, bot, checks)
	if err != nil {
		return nil, err
	}
	var denied []string
	for _, o := range view.Organizations {
		for _, v := range o.Decisions {
			if !v.Allow {
				denied = append(denied, v.Target)
			}
		}
	}
	return denied, nil
}

// containEgress has bot declare none of the hosts its owner declared.
func containEgress(ctx context.Context, p EgressPlace, bot string) error {
	described, err := p.Describe(ctx, bot)
	if err != nil {
		return err
	}
	return p.NarrowEgress(ctx, bot, checked(described))
}

// releaseWait is how long lifting an organization's narrowing waits for
// a task of the bot, whose owner may have started it again. A task that
// runs longer is left alone, and the next round lifts it.
const releaseWait = 10 * time.Second

// releaseEgress lifts what an organization narrowed and forbade bot. A
// bot that carries none of it, or that the place no longer holds, is
// left alone.
func releaseEgress(ctx context.Context, p EgressPlace, bot string) error {
	ctx, cancel := context.WithTimeout(ctx, releaseWait)
	defer cancel()
	err := p.ForbidToolCalls(ctx, bot, nil)
	if err == nil {
		err = p.Unnarrow(ctx, bot)
	}
	if errors.Is(err, place.ErrNotFound) {
		return nil
	}
	return err
}

// checked is every host a bot's owner declared, for its workspace and
// for its screen targets, each once: the hosts an organization's
// decision is asked about.
func checked(d place.Described) []string {
	hosts := slices.Clone(d.Settings.Environment.Internet)
	for _, h := range d.ScreenHosts {
		if !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}
