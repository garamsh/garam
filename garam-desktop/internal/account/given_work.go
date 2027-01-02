package account

import (
	"context"
	"path"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

var _ givenwork.Platform = RegisteredBots{}

// givenPages is how many pages of a bot's Inbox are read for what may
// start it, of givenListed links each. The list begins at the newest, so
// with more than that the older wait until those started.
const (
	givenPages  = 10
	givenListed = 100
)

// Owner implements givenwork.Platform.
func (p RegisteredBots) Owner(ctx context.Context) (string, error) {
	who, err := p.Client.Who(ctx)
	return who.ID, err
}

// InTeam implements givenwork.Platform.
func (p RegisteredBots) InTeam(ctx context.Context, organization, team string) ([]string, error) {
	return p.Client.TeamMembers(ctx, organization, path.Base(team))
}

// Given implements givenwork.Platform. It is read as the bot's owner:
// the bot has no run yet that its own token could name.
func (p RegisteredBots) Given(ctx context.Context, organization, slug string) ([]givenwork.Row, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	size, started := platformsdk.PageSize(givenListed), false
	params := &platformsdk.ListBotInboxParams{PageSize: &size, Started: &started}
	var out []givenwork.Row
	for range givenPages {
		resp, err := api.ListBotInboxWithResponse(ctx, organization, slug, params)
		if err != nil {
			return nil, errorx.Wrap(err, "list what the bot was given", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			return nil, refusal(resp.HTTPResponse, resp.Body)
		}
		for _, r := range resp.JSON200.Rows {
			if row, ok := givenRow(r); ok {
				out = append(out, row)
			}
		}
		if params.PageToken = resp.JSON200.NextPageToken; params.PageToken == nil {
			break
		}
	}
	return out, nil
}

// givenRow is r as what may start the bot, false for a row that starts
// nothing. What a garam of before leaves out is read as started and as
// holding outside words.
func givenRow(r platformsdk.InboxRow) (givenwork.Row, bool) {
	if r.Started == nil || *r.Started || r.Done {
		return givenwork.Row{}, false
	}
	at, _, _ := strings.Cut(string(r.Link), "#")
	out := givenwork.Row{ID: r.Id, Link: at, At: r.At, Outside: r.Outside == nil || bool(*r.Outside)}
	if r.From != nil {
		out.From, out.FromBot = r.From.Id, r.From.Bot
	}
	switch {
	case r.Kind == platformsdk.InboxTask && r.Of.Type == platformsdk.InboxOfMove && r.Of.Move != nil:
		out.Of, out.Move = givenwork.OfMove, string(*r.Of.Move)
	case r.Of.Type == platformsdk.InboxOfComment:
		out.Of, out.Mentioned = givenwork.OfComment, r.Of.Mentioned != nil && *r.Of.Mentioned
	case r.Kind == platformsdk.InboxEvent && r.Of.Type == platformsdk.InboxOfCall:
		out.Of, out.Call = givenwork.OfCall, r.Of.Id
	default:
		return givenwork.Row{}, false
	}
	return out, true
}
