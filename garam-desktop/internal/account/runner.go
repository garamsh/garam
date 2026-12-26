package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// RunnerReport is one telling of what the bots of this PC are doing.
type RunnerReport struct {
	Revision int64
	// All says Changes replaces all that garam has of the PC.
	All     bool
	Changes []RunnerBot
}

// RunnerBot is one bot's state, as the API spells it.
type RunnerBot struct {
	GRN   string
	State string
}

// RunnerAnswer is what garam holds of the PC, and the bots whose entries
// it did not keep.
type RunnerAnswer struct {
	Revision int64
	Refused  []string
	// Errands says that an errand waits for a bot of this PC.
	Errands bool
	// Webhooks says that a request from outside waits for one.
	Webhooks bool
}

// ErrRunnerUnserved is a garam that takes no PC's report.
var ErrRunnerUnserved = errorx.New(errorx.KindUnimplemented, "garam takes no report of a PC's bots")

// ReportRunner tells garam what the bots are doing, as the signed-in
// person.
func (p RegisteredBots) ReportRunner(ctx context.Context, r RunnerReport) (RunnerAnswer, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return RunnerAnswer{}, err
	}
	report := platformsdk.RunnerReport{Revision: r.Revision}
	if r.All {
		report.All = &r.All
	}
	if r.All || len(r.Changes) > 0 {
		changes := make([]platformsdk.RunnerBot, 0, len(r.Changes))
		for _, c := range r.Changes {
			changes = append(changes, platformsdk.RunnerBot{Bot: c.GRN, Status: platformsdk.PresenceState(c.State)})
		}
		report.Changes = &changes
	}
	resp, err := api.ReportMyRunnerWithResponse(ctx, report)
	if err != nil {
		return RunnerAnswer{}, errorx.Wrap(err, "tell garam what the bots are doing", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode == http.StatusNotFound {
		return RunnerAnswer{}, ErrRunnerUnserved
	}
	if resp.JSON200 == nil {
		return RunnerAnswer{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return RunnerAnswer{
		Revision: resp.JSON200.Revision, Refused: resp.JSON200.Refused, Errands: resp.JSON200.Errands,
		Webhooks: resp.JSON200.Webhooks != nil && *resp.JSON200.Webhooks,
	}, nil
}
