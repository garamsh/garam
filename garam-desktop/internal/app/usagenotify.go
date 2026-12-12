package app

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// usageEvery is how long after one read the organizations' bot usage is
// read again.
const usageEvery = time.Minute

// usageStopped is the notice the platform keeps when an organization's
// bots on the default bot cluster were stopped because the month's run
// time was used up.
const usageStopped = "stopped"

// roleOwner and roleAdmin are the roles that are told of a stop.
const (
	roleOwner = "owner"
	roleAdmin = "admin"
)

// UsageNotifier tells the person, where they own or administer an
// organization, that the organization's bots on the default bot
// cluster were stopped for the month's run time, once for each stop.
type UsageNotifier struct {
	organizations organization.Service
	send          func(Notification) error
	sleep         place.Sleep
	speech        *Speech
	// seen holds the stops told of or read at the first pass, by
	// organization and the moment of the notice.
	seen map[string]bool
	// primed says a pass read every organization it meant to, so what
	// the next one finds is new.
	primed bool
}

// NewUsageNotifier returns a UsageNotifier that reads organizations,
// tells by send in the language speech picks and waits between reads
// by sleep.
func NewUsageNotifier(
	organizations organization.Service, send func(Notification) error, sleep place.Sleep, speech *Speech,
) *UsageNotifier {
	return &UsageNotifier{organizations: organizations, send: send, sleep: sleep, speech: speech}
}

// Run reads until ctx ends, and reports each failure to failed. The
// first read tells nothing, as the Bots' does: the organization's page
// shows the stops it holds, and a stop is told once for the run that
// saw it happen.
func (n *UsageNotifier) Run(ctx context.Context, failed func(error)) {
	for ctx.Err() == nil {
		n.observe(ctx, failed)
		if n.sleep(ctx, usageEvery) != nil {
			return
		}
	}
}

// observe reads each joined organization the person administers and
// tells of the stops new since the last read. An organization that
// could not be read keeps what was known of it.
func (n *UsageNotifier) observe(ctx context.Context, failed func(error)) {
	readCtx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	overview, err := n.organizations.Overview(readCtx)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, organization.ErrSignedOut) {
			failed(err)
		}
		return
	}
	if n.seen == nil {
		n.seen = map[string]bool{}
	}
	complete := true
	for _, joined := range overview.Joined {
		role, err := n.organizations.Role(readCtx, joined.ID)
		if err != nil {
			complete = false
			n.report(ctx, err, failed)
			continue
		}
		if role != roleOwner && role != roleAdmin {
			continue
		}
		usage, err := n.organizations.BotUsage(readCtx, joined.ID)
		if err != nil {
			complete = false
			n.report(ctx, err, failed)
			continue
		}
		for _, notice := range usage.Notices {
			key := joined.ID + "|" + notice.At.Format(time.RFC3339Nano)
			if notice.Kind != usageStopped || n.seen[key] {
				continue
			}
			n.seen[key] = true
			if !n.primed {
				continue
			}
			title, body := usageStopWords(n.speech.Tongue(ctx), joined.Name)
			if err := n.send(Notification{ID: "usage-stopped-" + key, Title: title, Body: body}); err != nil {
				failed(err)
			}
		}
	}
	n.primed = n.primed || complete
}

// report passes err to failed unless it is only that nobody is signed
// in or the run ended.
func (n *UsageNotifier) report(ctx context.Context, err error, failed func(error)) {
	if ctx.Err() == nil && !errors.Is(err, organization.ErrSignedOut) {
		failed(err)
	}
}
