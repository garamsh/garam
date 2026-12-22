package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const (
	// presenceEvery is how often a bot says it is here, though nothing changed (garam-server ADR-0395
	// decision 3).
	presenceEvery = 30 * time.Second
	// presenceGap is how long after a report a change waits: garam answers 204 to one that comes within
	// 2 seconds and keeps none of it.
	presenceGap = 2500 * time.Millisecond
	// presenceRetry is how long the first report that failed waits, doubling up to presenceEvery.
	presenceRetry = 5 * time.Second
	// presenceLook is how often the task in hand is looked at for a change to tell at once.
	presenceLook = 2 * time.Second
)

// The states a cluster's bot reports.
const (
	presenceOnline  = "online"
	presenceWorking = "working"
)

// presence tells garam whether the bot of a controller binding is at work (reportBotPresence), with the
// token its mailbox is polled with. It sends the state alone: no word of the task, and no page.
type presence struct {
	mailbox *Mailbox
	working func() bool
	now     func() time.Time
	sleep   func(ctx context.Context, d time.Duration) error
	logger  *slog.Logger
}

// run reports until ctx ends: a change once presenceGap has passed, and every presenceEvery. A report
// that failed is made again, and a working answered 400 is told online until the process starts again. No
// refusal is told of the token: a garam that does not serve the route to a bot's token answers 401 or 404.
func (p *presence) run(ctx context.Context) {
	var told, failure string
	var at time.Time
	var backoff time.Duration
	onlineOnly := false
	for ctx.Err() == nil {
		state := presenceOnline
		if !onlineOnly && p.working() {
			state = presenceWorking
		}
		wait := presenceLook
		if since := p.now().Sub(at); since >= presenceEvery || state != told && since >= presenceGap {
			status, err := p.report(ctx, state)
			switch {
			case status == http.StatusBadRequest && state == presenceWorking:
				onlineOnly, told = true, ""
				continue
			case err == nil:
				told, at, backoff, failure = state, p.now(), 0, ""
			default:
				if status == http.StatusUnauthorized || status == http.StatusNotFound {
					wait = presenceEvery
				} else {
					backoff = min(max(2*backoff, presenceRetry), presenceEvery)
					wait = backoff
				}
				// A token not yet obtained is its source's to tell of.
				if !errors.Is(err, errNoControllerToken) && err.Error() != failure && ctx.Err() == nil {
					failure = err.Error()
					p.logger.Warn("presence not reported", "error", err)
				}
			}
		}
		if p.sleep(ctx, wait) != nil {
			return
		}
	}
}

// report sends state once, and answers garam's status where it answered.
func (p *presence) report(ctx context.Context, state string) (int, error) {
	got, err := p.mailbox.cfg.request(ctx, p.mailbox.httpClient, http.MethodPut, "/presence", "",
		[]byte(`{"status":"`+state+`"}`))
	if err != nil {
		return 0, fmt.Errorf("report presence: %w", err)
	}
	if got.status != http.StatusNoContent {
		return got.status, fmt.Errorf("garam refused the presence report: %d %s", got.status, refusalCode(got.body))
	}
	return got.status, nil
}
