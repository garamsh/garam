package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// BotConnections calls the tools of the organizations' connections as
// each registered bot, in the run that ctx names (ADR-0483, garam-server
// ADR-0483). The service's token stays at garam.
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
func (b BotConnections) Tools(ctx context.Context, bot string) ([]bottool.ConnectionTool, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, actionToolCall)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok && hasNone(refusal.Status, refusal.Code, refusal.Reason) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []bottool.ConnectionTool
	for page := (platformsdk.ListBotConnectionToolsParams{}); ; {
		resp, err := api.ListBotConnectionToolsWithResponse(ctx, a.Organization, a.Slug, &page)
		if err != nil {
			return nil, errorx.Wrap(err, "list the connections' tools", errorx.KindUnavailable)
		}
		if resp.JSON200 == nil {
			err := refusal(resp.HTTPResponse, resp.Body)
			code, _, _ := errorx.CodeOf(err)
			if r, ok := errors.AsType[refused](err); ok && (code == codeUnsupported || hasNone(r.status, r.code, r.code)) {
				return nil, nil
			}
			return nil, err
		}
		for _, t := range resp.JSON200.Tools {
			tool, err := connectionTool(t)
			if err != nil {
				return nil, err
			}
			all = append(all, tool)
		}
		next := resp.JSON200.NextPageToken
		if next == nil || *next == "" {
			return all, nil
		}
		page.PageToken = next
	}
}

// hasNone says whether garam's refusal is that the bot has no tools in
// the run: it may have none, or garam is from before them and knows
// nothing of their action.
func hasNone(status int, code, reason string) bool {
	return code == codeScopeUnknown || status == http.StatusForbidden && reason != codeRunOver && reason != codeNoRun
}

func connectionTool(t platformsdk.BotConnectionTool) (bottool.ConnectionTool, error) {
	schema := json.RawMessage(`{"type":"object"}`)
	if t.InputSchema != nil {
		var err error
		if schema, err = json.Marshal(*t.InputSchema); err != nil {
			return bottool.ConnectionTool{}, errorx.Wrap(err, "read the arguments of "+t.Name)
		}
	}
	return bottool.ConnectionTool{
		Name: t.Name, Connection: t.Connection, Tool: t.Tool, Description: text(t.Description), Schema: schema,
		Reads: t.Reads != nil && *t.Reads,
	}, nil
}

// connectionRefusals are what a bot is told of each refusal of a call
// that garam codes. None of them was made.
var connectionRefusals = map[string]string{
	"connection.not_given":   "It was not made: you do not have this connection any more.",
	"connection.blocked":     "It was not made: a rule of your organization does not allow it.",
	"connection.person_only": "It was not made: this connection is for work that a person asked you for.",
	"connection.reconnect_needed": "It was not made: the connection has to be connected again first. Tell whoever gave " +
		"you the work that somebody who manages your organization's connections has to do that.",
	"connection.nobody_answers": "It was not made: somebody has to allow it first, and nobody answers for you. Tell " +
		"whoever gave you the work.",
	"connection.too_many_asks":       "It was not made: as many of your calls wait for an answer as may. Wait for one.",
	"connection.arguments_too_large": "It was not made: a call's arguments are at most 64 KiB.",
	"connection.call_limit": "It was not made: you called this connection as often as you may in a minute. " +
		"Wait a minute before you call it again.",
	"bot.run_restricted": "It was not made: what started this work is not given your organization's connections.",
}

// Call implements bottool.OrganizationConnections.
func (b BotConnections) Call(ctx context.Context, bot string, c bottool.ConnectionCall) (bottool.ConnectionAnswer, error) {
	api, a, _, err := BotBoard(b).as(ctx, bot, actionToolCall)
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok {
		kind := errorx.KindPermissionDenied
		if refusal.Status >= http.StatusInternalServerError {
			kind = errorx.KindUnavailable
		}
		err = errorx.New(kind, hubtool.Refused("garam", refusal.Status, refusal.Reason, "").Error())
	}
	if err != nil {
		return bottool.ConnectionAnswer{}, err
	}
	resp, err := api.CallBotConnectionToolWithResponse(ctx, a.Organization, a.Slug, platformsdk.ConnectionCallRequest{
		RequestId: c.Request, Connection: c.Connection, Tool: c.Tool, Arguments: c.Arguments,
	})
	if err != nil {
		return bottool.ConnectionAnswer{}, lost(errorx.Wrap(err, "call the connection's tool", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return bottool.ConnectionAnswer{}, unsureUnlessRefused(resp.HTTPResponse, connectionRefused(resp.HTTPResponse, resp.Body))
	}
	got := resp.JSON200
	return bottool.ConnectionAnswer{
		State: got.State, Reason: text(got.Reason), Answer: text(got.Answer), Words: text(got.Words),
		Cut: got.Cut != nil && *got.Cut,
	}, nil
}

// connectionRefused is why garam refused a call, as a bot is told it, of
// the refusal's kind.
func connectionRefused(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	if r, ok := errors.AsType[refused](err); ok {
		if said, ok := connectionRefusals[r.code]; ok {
			return errorx.New(r.Kind(), said)
		}
	}
	return errorx.New(errorx.KindOf(err), garamRefused(resp, body).Error())
}
