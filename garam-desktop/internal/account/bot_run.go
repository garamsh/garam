package account

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

var _ botrun.Platform = RegisteredBots{}

const (
	// codeRunOver is garam's reason where the run a token or a renewal
	// names has ended.
	codeRunOver = "bot.run_over"
	// codeRunState is its reason where the run named does not stand as
	// the request needs: one to go on from that was not cut off.
	codeRunState = "bot.run_state"
	// codeAskerLimit is its reason where who asked is at their limit.
	codeAskerLimit = "bot.asker_limit"
)

// BeginRun implements botrun.Platform.
func (p RegisteredBots) BeginRun(ctx context.Context, r botrun.Run) (botrun.Held, error) {
	request, err := uuid.Parse(r.Request)
	if err != nil {
		return botrun.Held{}, errorx.Wrap(err, "read the request to begin the run", errorx.KindInternal)
	}
	beginning := platformsdk.BotRunBeginning{Id: request}
	if r.Outside {
		beginning.Outside = &r.Outside
	}
	switch {
	case r.SplitFrom != "":
		from, err := uuid.Parse(r.SplitFrom)
		if err != nil {
			return botrun.Held{}, errorx.Wrap(err, "read the run this one is split from", errorx.KindInternal)
		}
		beginning.SplitFrom = &from
	case r.After == "" && len(r.Rows) > 0:
		beginning.Rows = &r.Rows
	case r.After == "":
		owner := true
		beginning.Owner, beginning.ByPerson = &owner, &r.ByPerson
	default:
		after, err := uuid.Parse(r.After)
		if err != nil {
			return botrun.Held{}, errorx.Wrap(err, "read the run this one follows", errorx.KindInternal)
		}
		beginning.After = &after
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return botrun.Held{}, err
	}
	resp, err := api.BeginBotRunWithResponse(ctx, r.Organization, r.Slug, beginning)
	if err != nil {
		return botrun.Held{}, errorx.Wrap(err, "begin the bot's run", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		err := p.runRefusal(resp.HTTPResponse, resp.Body)
		if beginning.Rows != nil && resp.StatusCode() == http.StatusTooManyRequests {
			after, _ := strconv.Atoi(resp.HTTPResponse.Header.Get("Retry-After"))
			said, _ := errors.AsType[refused](err)
			return botrun.Held{}, &botrun.LimitError{
				After: time.Duration(max(after, 0)) * time.Second, Asker: said.code == codeAskerLimit, Err: err,
			}
		}
		return botrun.Held{}, err
	}
	p.Client.servesRuns.Store(true)
	return heldRun(*resp.JSON200), nil
}

func heldRun(run platformsdk.BotRunHeld) botrun.Held {
	held := botrun.Held{ID: run.Run.String(), Kind: string(run.Kind), Stop: run.Stop, Outside: run.Outside}
	if run.Rows != nil {
		held.Rows = *run.Rows
	}
	if run.Conversation != nil {
		held.Conversation = *run.Conversation
	}
	if run.Askers != nil {
		for _, a := range *run.Askers {
			held.Askers = append(held.Askers, botrun.Asker{ID: a.Id, Name: a.Name, Bot: a.Bot})
		}
	}
	return held
}

// RenewRun implements botrun.Platform.
func (p RegisteredBots) RenewRun(ctx context.Context, r botrun.Run, outside bool) (bool, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return false, errorx.Wrap(err, "read the run to renew", errorx.KindInternal)
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return false, err
	}
	renewal := platformsdk.BotRunRenewal{}
	if outside {
		renewal.Outside = &outside
	}
	resp, err := api.RenewBotRunWithResponse(ctx, r.Organization, r.Slug, id, renewal)
	if err != nil {
		return false, errorx.Wrap(err, "renew the bot's run", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return false, p.knownRunRefusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Stop, nil
}

// EndRun implements botrun.Platform.
func (p RegisteredBots) EndRun(ctx context.Context, r botrun.Run, how botrun.Ending) error {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return errorx.Wrap(err, "read the run to end", errorx.KindInternal)
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.EndBotRunWithResponse(ctx, r.Organization, r.Slug, id,
		platformsdk.BotRunEnding{How: platformsdk.BotRunEndingHow(how)})
	if err != nil {
		return errorx.Wrap(err, "end the bot's run", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return p.knownRunRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// ForgetRun implements botrun.Platform.
func (p RegisteredBots) ForgetRun(r botrun.Run) {
	p.Client.session.ForgetBotRun(RegisteredBotGRN(r.Organization, r.Slug), r.ID)
}

// runRefusal is refusal in the words of botrun.Platform. A garam from
// before runs knows none of their routes. One that answered for a run
// knows them, so what has no answer of its own there is something before
// garam, which may pass.
func (p RegisteredBots) runRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	refused, _ := errors.AsType[refused](err)
	code, _, _ := errorx.CodeOf(err)
	switch {
	case refused.code == codeRunOver, refused.code == codeRunState:
		p.Client.servesRuns.Store(true)
		return botrun.ErrOver
	case resp.StatusCode >= http.StatusInternalServerError,
		code == codeUnsupported && p.Client.servesRuns.Load():
		return errorx.Wrap(err, "garam could not answer", errorx.KindUnavailable)
	case code == codeUnsupported:
		return botrun.ErrUnsupported
	case resp.StatusCode == http.StatusNotFound:
		p.Client.servesRuns.Store(true)
		return botrun.ErrUnknown
	}
	return err
}

// knownRunRefusal is runRefusal about a run that has an ID, which garam
// gave it.
func (p RegisteredBots) knownRunRefusal(resp *http.Response, body []byte) error {
	p.Client.servesRuns.Store(true)
	return p.runRefusal(resp, body)
}

// namesNoOpenRun says garam refused a token for the run it names, or for
// naming none, which says nothing of what was asked with it.
func namesNoOpenRun(err error) bool {
	refused, ok := errors.AsType[refused](err)
	return ok && (refused.code == codeRunOver || refused.code == codeNoRun)
}

// codeNoRun is garam's reason where a token names no run at a route that
// needs one.
const codeNoRun = "bot.no_run"
