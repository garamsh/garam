package app

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// usageEvery is how long after one read the organizations' bot usage is
// read again.
const usageEvery = time.Minute

// roleEvery is how long a role read is kept: a role changes rarely, and
// the usage read is the one made each time.
const roleEvery = 15 * time.Minute

// The notices that are told: usageStopped when an organization's bots on
// the default bot cluster were stopped because the month's run time was
// used up, usageEgressLimit once for each bot whose workspace its place
// stopped for its egress (garam#2902), and usageConcurrentBotCap once for
// each bot its place refused past the plan's cap of concurrent bots
// (garam#2744), and usageDiskFull once for each bot whose workspace its
// place stopped because it filled the disk the plan gives it
// (garam#2747).
const (
	usageStopped          = "stopped"
	usageEgressLimit      = "egress-limit"
	usageConcurrentBotCap = "concurrent-bot-cap"
	usageDiskFull         = "disk-full"
)

// botNoticeWords words each notice that names a bot, by its kind.
var botNoticeWords = map[string]func(t Tongue, org, bot string) (title, body string){
	usageEgressLimit:      egressStopWords,
	usageConcurrentBotCap: concurrentBotCapWords,
	usageDiskFull:         diskFullWords,
}

// roleOwner and roleAdmin are the roles that are told of a stop.
const (
	roleOwner = "owner"
	roleAdmin = "admin"
)

// UsageTold keeps the moment of the last stop of an organization's
// bots that the person was told of.
type UsageTold interface {
	// Told answers that moment, and false where the organization was
	// never read.
	Told(ctx context.Context, organization string) (time.Time, bool, error)
	// SetTold keeps at as that moment.
	SetTold(ctx context.Context, organization string, at time.Time) error
}

// UsageNotifier tells the person, where they own or administer an
// organization, that the organization's bots on the default bot
// cluster were stopped for the month's run time, that a bot's workspace
// was stopped for its egress, and that a bot was refused past the plan's
// cap of concurrent bots, once for each. A stop that
// happened while the app was closed is told when it opens.
type UsageNotifier struct {
	organizations organization.Service
	told          UsageTold
	send          func(Notification) error
	sleep         place.Sleep
	speech        *Speech
	now           func() time.Time
	roles         map[string]cachedRole
}

type cachedRole struct {
	role string
	at   time.Time
}

// NewUsageNotifier returns a UsageNotifier that reads organizations,
// keeps what it told in told, tells by send in the language speech
// picks and waits between reads by sleep.
func NewUsageNotifier(
	organizations organization.Service, told UsageTold, send func(Notification) error, sleep place.Sleep,
	speech *Speech,
) *UsageNotifier {
	return &UsageNotifier{
		organizations: organizations, told: told, send: send, sleep: sleep, speech: speech,
		now: time.Now, roles: map[string]cachedRole{},
	}
}

// Run reads until ctx ends, and reports each failure to failed.
func (n *UsageNotifier) Run(ctx context.Context, failed func(error)) {
	for ctx.Err() == nil {
		n.observe(ctx, failed)
		if n.sleep(ctx, usageEvery) != nil {
			return
		}
	}
}

// observe reads each joined organization the person administers. One
// that cannot be read is reported and leaves the others to be read.
func (n *UsageNotifier) observe(ctx context.Context, failed func(error)) {
	readCtx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	overview, err := n.organizations.Overview(readCtx)
	if err != nil {
		n.report(ctx, err, failed)
		return
	}
	for _, joined := range overview.Joined {
		if err := n.observeOne(ctx, readCtx, joined); err != nil {
			n.report(ctx, errorx.Wrap(err, "read the usage of "+joined.ID), failed)
		}
	}
}

// observeOne tells of the stops of one organization after the last one
// told. An organization read for the first time is told nothing: its
// stops so far are on its usage page, and what is told is what comes
// after.
func (n *UsageNotifier) observeOne(ctx, readCtx context.Context, joined organization.Joined) error {
	role, err := n.role(readCtx, joined.ID)
	if err != nil {
		return err
	}
	if role != roleOwner && role != roleAdmin {
		return nil
	}
	usage, err := n.organizations.BotUsage(readCtx, joined.ID)
	if err != nil {
		if errorx.IsKind(err, errorx.KindUnavailable) {
			return nil // the deployment meters nothing, or is out of reach
		}
		return err
	}
	last, known, err := n.told.Told(readCtx, joined.ID)
	if err != nil {
		return err
	}
	if !known {
		last = n.now()
		for _, notice := range usage.Notices {
			if told(notice) && notice.At.After(last) {
				last = notice.At
			}
		}
		return n.told.SetTold(readCtx, joined.ID, last)
	}
	for _, notice := range usage.Notices {
		if !told(notice) || !notice.At.After(last) {
			continue
		}
		title, body := usageStopWords(n.speech.Tongue(ctx), joined.Name)
		id := "usage-stopped-" + joined.ID + "-" + notice.At.UTC().Format(time.RFC3339Nano)
		if words, names := botNoticeWords[notice.Kind]; names {
			title, body = words(n.speech.Tongue(ctx), joined.Name, notice.Bot)
			id = "usage-" + notice.Kind + "-" + joined.ID + "-" + notice.Bot + "-" + notice.At.UTC().Format(time.RFC3339Nano)
		}
		if err := n.send(Notification{ID: id, Title: title, Body: body}); err != nil {
			return err
		}
		if err := n.told.SetTold(readCtx, joined.ID, notice.At); err != nil {
			return err
		}
		last = notice.At
	}
	return nil
}

// told reports whether a notice is one the person is told of.
func told(notice organization.UsageNotice) bool {
	_, names := botNoticeWords[notice.Kind]
	return notice.Kind == usageStopped || names
}

// role answers the person's role in the organization, kept for
// roleEvery.
func (n *UsageNotifier) role(ctx context.Context, id string) (string, error) {
	if kept, ok := n.roles[id]; ok && n.now().Sub(kept.at) < roleEvery {
		return kept.role, nil
	}
	role, err := n.organizations.Role(ctx, id)
	if err != nil {
		return "", err
	}
	n.roles[id] = cachedRole{role: role, at: n.now()}
	return role, nil
}

// report passes err to failed unless it is only that nobody is signed
// in or the run ended.
func (n *UsageNotifier) report(ctx context.Context, err error, failed func(error)) {
	if ctx.Err() == nil && !errors.Is(err, organization.ErrSignedOut) {
		failed(err)
	}
}
