package bottasks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// The tools of the organization's connections (garam ADR-0483 decision 12). garam-server decides each call, makes
// it and keeps the service's token, so nothing of the service reaches the cluster, and there is no other way to it
// from here.

// scopeConnections is what the connections' routes need.
const scopeConnections = "iam:bot.tool-call"

const (
	// connectedKept is how long the tools a bot was listed in a run stand before they are read again, and
	// unreadKept how long it is taken that they cannot be read.
	connectedKept = time.Minute
	unreadKept    = 10 * time.Second
	// listWithin bounds reading them, as the bot's engine waits for its tools before it begins.
	listWithin = 15 * time.Second
	// listPages bounds the pages read: a list is at most daemon.MaxTools tools, 100 a page.
	listPages = 4
	// callWithin is Service.callWithin: below the 2 minutes a workspace's tool proxy waits for an answer. It is
	// counted from the request on, so that reading the tools before the call is in it.
	callWithin = 110 * time.Second
	// firstWait is Service.firstWait, which doubles up to lastWait.
	firstWait = time.Second
	lastWait  = 10 * time.Second
)

var (
	// errNotConnected is garam giving the run no tools of connections: a kind of run that has none, a garam of
	// before them, or a run that ended.
	errNotConnected = errors.New("there are no connections here")
	// errNoAnswer is a call garam was sent and answered nothing that settles it.
	errNoAnswer = errors.New("it is not known whether the call was made")
	// errUnread is the call of a name that may be a tool of a connection while those cannot be read.
	errUnread = errors.New("nothing was sent: the tools of your organization's connections cannot be read now. " +
		"Try again in a little while")
)

// unreadNote tells a bot that it may miss tools it has.
const unreadNote = "The tools of your organization's connections cannot be read now, so none is listed here. Where " +
	"your work needs one of them, say so, and do not reach that service another way."

// connected is the tools of connections a bot has in one run.
type connected struct {
	run   string
	until time.Time
	tools []hubtool.ConnectionTool
	// unread is whether they could not be read, and none were read before in the run.
	unread bool
}

// inTime is ctx until the request it is of has to be answered.
func (s *Service) inTime(ctx context.Context) (context.Context, context.CancelFunc) {
	began := toolproxy.CallBegan(ctx)
	if began.IsZero() {
		began = time.Now()
	}
	return context.WithDeadline(ctx, began.Add(s.callWithin))
}

// tool is the one a model calls by name.
func (c connected) tool(name string) (hubtool.ConnectionTool, bool) {
	at := slices.IndexFunc(c.tools, func(t hubtool.ConnectionTool) bool { return t.Name == name })
	if at < 0 {
		return hubtool.ConnectionTool{}, false
	}
	return c.tools[at], true
}

// connections is the tools held has in the run of the request ctx is of, and none in a request of no run. Where
// they cannot be read, those read before in the run stand.
func (s *Service) connections(ctx context.Context, bot toolproxy.Bot, held Bot) connected {
	run, way := toolproxy.CallRun(ctx)
	if run == "" {
		return connected{}
	}
	s.called(ctx, bot, held.GRN)
	s.mu.Lock()
	had := s.connected[held.GRN]
	s.mu.Unlock()
	if had.run != run {
		had = connected{run: run}
	}
	now := s.cfg.Now()
	if now.Before(had.until) {
		return had
	}
	tools, err := s.readConnections(ctx, held.GRN, run, way)
	switch {
	case err == nil:
		had = connected{run: run, until: now.Add(connectedKept), tools: tools}
	case errors.Is(err, errNotConnected):
		had = connected{run: run, until: now.Add(connectedKept)}
	default:
		s.cfg.Log.WarnContext(ctx, "a bot is listed no tools of its organization's connections", "bot", held.GRN, "error", err)
		// From when it was known, as finding out may have taken longer than that.
		had.until, had.unread = s.cfg.Now().Add(unreadKept), len(had.tools) == 0
	}
	s.mu.Lock()
	s.connected[held.GRN] = had
	s.mu.Unlock()
	return had
}

// connectionPage is a page of listBotConnectionTools.
type connectionPage struct {
	Tools []hubtool.ConnectionTool `json:"tools"`
	Next  string                   `json:"nextPageToken"`
}

// readConnections reads the tools the bot grn names has in run, or errNotConnected.
func (s *Service) readConnections(ctx context.Context, grn, run string, way bool) ([]hubtool.ConnectionTool, error) {
	ctx, cancel := context.WithTimeout(ctx, listWithin)
	defer cancel()
	as, err := s.as(grn, run, way)
	if err != nil {
		return nil, err
	}
	var tools []hubtool.ConnectionTool
	query := url.Values{}
	for range listPages {
		var page connectionPage
		err := as.send(ctx, call{
			method: http.MethodGet, path: as.connectionPath("/connection-tools"), query: query,
			scope: []string{scopeConnections}, by: garamItself, absent: errNotConnected,
			told: func(status int) (error, bool) {
				return errNotConnected, status < http.StatusInternalServerError && status != http.StatusTooManyRequests
			},
		}, &page)
		switch {
		case errors.Is(err, errTokenRefused), errors.Is(err, hubtool.ErrRunOver), errors.Is(err, hubtool.ErrNoRun),
			errors.Is(err, hubtool.ErrNoWay):
			return nil, errNotConnected
		case err != nil:
			return nil, err
		}
		tools = append(tools, page.Tools...)
		if page.Next == "" {
			break
		}
		query = url.Values{"pageToken": {page.Next}}
	}
	return tools, nil
}

func (t tasks) connectionPath(route string) string {
	return "/v1/orgs/" + t.org + "/bots/" + t.slug + route
}

// offeredWith is the entry's tools with those of had after them, cut as garam ADR-0223 decision 5 cuts a list.
// How a call ended is read in any run: the one that begins once a call was answered may have no tool of a
// connection any more.
func offeredWith(had connected) []daemon.Tool {
	tools := offered()
	if had.run == "" {
		return tools
	}
	tools = append(tools, served(hubtool.ConnectionCallTool()))
	for _, t := range had.tools {
		if len(tools) == daemon.MaxTools {
			break
		}
		tool := served(t.Listed())
		if t.Reads {
			tool.Annotations = json.RawMessage(`{"readOnlyHint":true}`)
		}
		// The service wrote the schema, and one the harness's protocol takes none of would take the list along.
		if daemon.CheckToolList(daemon.ToolList{Tools: []daemon.Tool{tool}}) == nil {
			tools = append(tools, tool)
		}
	}
	return tools
}

// connectionRequest is the body of callBotConnectionTool.
type connectionRequest struct {
	ID         string          `json:"requestId"`
	Connection string          `json:"connection"`
	Tool       string          `json:"tool"`
	Arguments  json.RawMessage `json:"arguments"`
}

// callConnection makes one call of tool and answers what the bot is told of it, and whether as a failure. What had
// no answer is asked again under the same name, which garam answers with the call as it stands and makes none for
// (garam-server ADR-0477 decision 7), until ctx ends.
func (t tasks) callConnection(ctx context.Context, tool hubtool.ConnectionTool, arguments json.RawMessage) (hubtool.Answer, bool, error) {
	asked := call{
		method: http.MethodPost, path: t.connectionPath("/connection-calls"), scope: []string{scopeConnections},
		body: connectionRequest{ID: uuid.NewString(), Connection: tool.Connection, Tool: tool.Tool, Arguments: arguments},
		by:   garamItself, unsure: errNoAnswer, decided: true, within: t.service.callWithin,
		told: func(status int) (error, bool) {
			return errors.New("nothing was sent: the service has no such tool any more"), status == http.StatusNotFound
		},
	}
	sent := false
	for wait := t.service.firstWait; ; wait = min(2*wait, lastWait) {
		var made hubtool.ConnectionCall
		err := t.send(ctx, asked, &made)
		switch {
		case err == nil && !made.Handing():
			said, failed := made.Said()
			return said, failed, nil
		case err != nil && !sent && !errors.Is(err, errNoAnswer):
			return hubtool.Answer{}, true, err
		}
		// From here on no refusal says that nothing was done: the one before may have been taken.
		sent = true
		select {
		case <-ctx.Done():
			said, failed := hubtool.ConnectionCall{Service: tool.Connection, State: hubtool.CallUnclear}.Said()
			return said, failed, nil
		case <-time.After(wait):
		}
	}
}

// readConnection answers what the bot is told of the call the arguments name.
func (t tasks) readConnection(ctx context.Context, arguments json.RawMessage) (hubtool.Answer, bool, error) {
	id, err := hubtool.ConnectionCallID(arguments)
	if err != nil {
		return hubtool.Answer{}, true, err
	}
	at, err := segment(id)
	if err != nil {
		return hubtool.Answer{}, true, err
	}
	var made hubtool.ConnectionCall
	if err := t.send(ctx, call{
		method: http.MethodGet, path: t.connectionPath("/connection-calls/" + at), scope: []string{scopeConnections}, by: garamItself,
	}, &made); err != nil {
		return hubtool.Answer{}, true, err
	}
	said, failed := made.Said()
	return said, failed, nil
}
