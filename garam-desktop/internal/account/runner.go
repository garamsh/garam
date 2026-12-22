package account

import (
	"context"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/presence"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

var _ presence.Runner = RegisteredBots{}

// ReportRunner implements presence.Runner as the signed-in person.
func (p RegisteredBots) ReportRunner(ctx context.Context, r presence.Report) (presence.Answer, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return presence.Answer{}, err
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
		return presence.Answer{}, errorx.Wrap(err, "tell garam what the bots are doing", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode == http.StatusNotFound {
		return presence.Answer{}, presence.ErrUnserved
	}
	if resp.JSON200 == nil {
		return presence.Answer{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return presence.Answer{Revision: resp.JSON200.Revision, Refused: resp.JSON200.Refused}, nil
}
