package account

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// BotConnections calls the tools of the organizations' connections as
// each registered bot, in the run that ctx names (ADR-0483, garam-server
// ADR-0477). The service's token stays at garam.
type BotConnections struct {
	Client *Client
	Acting Acting
}

var _ bottool.OrganizationConnections = BotConnections{}

// Connections is the bottool.OrganizationConnections of the bots that
// act through p's client, each as itself.
func (p RegisteredBots) Connections(acting Acting) bottool.OrganizationConnections {
	return BotConnections{Client: p.Client, Acting: acting}
}

// Tools implements bottool.OrganizationConnections.
func (b BotConnections) Tools(ctx context.Context, bot string) ([]hubtool.ConnectionTool, error) {
	l, err := b.list(ctx, bot)
	return l.tools, err
}

// ForWorkers implements bottool.OrganizationConnections.
func (b BotConnections) ForWorkers(ctx context.Context, bot string) (bottool.WorkerConnectionList, error) {
	l, err := b.list(ctx, bot)
	if err != nil || !l.refusesAsked {
		return bottool.WorkerConnectionList{Organization: l.organization}, err
	}
	return bottool.WorkerConnectionList{Organization: l.organization, Tools: l.tools, PersonOnly: l.personOnly}, nil
}

// listed is garam's list of a bot's connections' tools.
type listed struct {
	organization string
	tools        []hubtool.ConnectionTool
	personOnly   []string
	// refusesAsked says garam reads refuseAsked of a call.
	refusesAsked bool
}

func (b BotConnections) list(ctx context.Context, bot string) (listed, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, actionToolCall)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok && hasNone(ctx, bot, refusal.Status, refusal.Code, refusal.Reason) {
		return listed{}, nil
	}
	if err != nil {
		return listed{}, err
	}
	all := listed{organization: a.Organization}
	for page := (platformsdk.ListBotConnectionToolsParams{}); ; {
		resp, err := api.ListBotConnectionToolsWithResponse(ctx, a.Organization, a.Slug, &page)
		if err != nil {
			return listed{}, errorx.Wrap(err, "list the connections' tools", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			err := refusal(resp.HTTPResponse, resp.Body)
			code, _, _ := errorx.CodeOf(err)
			if r, ok := errors.AsType[refused](err); ok && (code == codeUnsupported || hasNone(ctx, bot, r.status, r.code, r.code)) {
				return listed{}, nil
			}
			return listed{}, err
		}
		// Of the bytes, as the arguments' schema is passed on as it is.
		var read struct {
			Tools []hubtool.ConnectionTool `json:"tools"`
		}
		if err := json.Unmarshal(resp.Body, &read); err != nil {
			return listed{}, errorx.Wrap(err, "read the connections' tools")
		}
		all.tools = append(all.tools, read.Tools...)
		for _, t := range resp.JSON200.Tools {
			if t.PersonOnly != nil && *t.PersonOnly {
				all.personOnly = append(all.personOnly, t.Name)
			}
		}
		all.refusesAsked = resp.JSON200.RefusesAsked != nil && *resp.JSON200.RefusesAsked
		next := resp.JSON200.NextPageToken
		if next == nil || *next == "" {
			return all, nil
		}
		page.PageToken = next
	}
}

// codeAskedFirst is garam's reason where a call with refuseAsked is one a
// person would be asked about first.
const codeAskedFirst = "connection.asked_first"

// codeRunRestricted is garam's reason where a run may use no connections,
// such as one that an email began.
const codeRunRestricted = "bot.run_restricted"

// hasNone says whether garam's refusal is that the bot has no tools in
// the run: it may have none, or garam is from before them and knows
// nothing of their action. A refusal that is neither of those two in so
// many words is logged, since a person may have to mend what it tells of.
func hasNone(ctx context.Context, bot string, status int, code, reason string) bool {
	if code == codeScopeUnknown || reason == codeRunRestricted {
		return true
	}
	if status != http.StatusForbidden || reason == codeRunOver || reason == codeNoRun {
		return false
	}
	slog.WarnContext(ctx, "garam gives the bot no tools of its organization's connections",
		"bot", bot, "status", status, "reason", reason)
	return true
}

// Call implements bottool.OrganizationConnections.
func (b BotConnections) Call(ctx context.Context, bot string, c bottool.ConnectionRequest) (hubtool.ConnectionCall, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, actionToolCall)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok {
		err = errorx.New(errorx.KindPermissionDenied, hubtool.Refused("garam", refusal.Status, refusal.Reason, "").Error())
	}
	if err != nil {
		return hubtool.ConnectionCall{}, err
	}
	request := platformsdk.ConnectionCallRequest{
		RequestId: c.Request, Connection: c.Connection, Tool: c.Tool, Arguments: c.Arguments,
	}
	if c.RefuseAsked {
		request.RefuseAsked = &c.RefuseAsked
	}
	resp, err := api.CallBotConnectionToolWithResponse(ctx, a.Organization, a.Slug, request)
	if err != nil {
		return hubtool.ConnectionCall{}, lost(errorx.Wrap(err, "call the connection's tool", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		if r, ok := errors.AsType[refused](refusal(resp.HTTPResponse, resp.Body)); ok && r.code == codeAskedFirst {
			return hubtool.ConnectionCall{}, bottool.ErrAskedFirst
		}
		return hubtool.ConnectionCall{}, unsureUnlessRefused(resp.HTTPResponse, refusedAs(resp.HTTPResponse, resp.Body))
	}
	var made hubtool.ConnectionCall
	if err := json.Unmarshal(resp.Body, &made); err != nil {
		return hubtool.ConnectionCall{}, lost(errorx.Wrap(err, "read how the connection's call ended"))
	}
	return made, nil
}

// Read implements bottool.OrganizationConnections.
func (b BotConnections) Read(ctx context.Context, bot, id string) (hubtool.ConnectionCall, error) {
	if err := named(id); err != nil {
		return hubtool.ConnectionCall{}, err
	}
	api, a, _, err := BotBoard(b).as(ctx, bot, actionToolCall)
	if err != nil {
		return hubtool.ConnectionCall{}, err
	}
	resp, err := api.ReadConnectionCallWithResponse(ctx, a.Organization, a.Slug, id)
	if err != nil {
		return hubtool.ConnectionCall{}, errorx.Wrap(err, "read the connection's call", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return hubtool.ConnectionCall{}, refusedAs(resp.HTTPResponse, resp.Body)
	}
	var made hubtool.ConnectionCall
	if err := json.Unmarshal(resp.Body, &made); err != nil {
		return hubtool.ConnectionCall{}, errorx.Wrap(err, "read the connection's call")
	}
	return made, nil
}

// named refuses an identifier a bot gave that would name another route.
func named(id string) error {
	if id == "" || id == "." || id == ".." {
		return errorx.New(errorx.KindInvalidArgument, "that is no identifier garam gave")
	}
	return nil
}

// refusedAs is garamRefused of the refusal's kind.
func refusedAs(resp *http.Response, body []byte) error {
	return errorx.New(errorx.KindOf(refusal(resp, body)), garamRefused(resp, body).Error())
}
