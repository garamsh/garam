package bot

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const (
	// presenceEvery is how often a bot says it is here, though nothing changed (garam-server ADR-0395
	// decision 3).
	presenceEvery = 30 * time.Second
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

// run reports until ctx ends: at once where the state changes, and every presenceEvery. A garam that
// answers working with 400 is told online in its place until the process starts again. Any other refusal
// is logged as it first comes and asked again: a garam that does not serve the route to a bot's token
// answers 401 or 404, which says nothing against the token, so its source is not told of it.
func (p *presence) run(ctx context.Context) {
	var told, failure string
	var at time.Time
	onlineOnly := false
	for ctx.Err() == nil {
		state := presenceOnline
		if !onlineOnly && p.working() {
			state = presenceWorking
		}
		if state != told || p.now().Sub(at) >= presenceEvery {
			status, err := p.report(ctx, state)
			if status == http.StatusBadRequest && state == presenceWorking {
				onlineOnly, told = true, ""
				continue
			}
			told, at = state, p.now()
			said := ""
			if err != nil {
				said = err.Error()
			}
			if said != "" && said != failure && ctx.Err() == nil {
				p.logger.Warn("presence not reported", "error", err)
			}
			failure = said
		}
		if p.sleep(ctx, presenceLook) != nil {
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
