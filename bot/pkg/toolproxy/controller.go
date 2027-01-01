package toolproxy

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	toolproxy "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
)

// ErrUnknownTool is a call of an MCP tool absent from the list a Sink holds, answered as MCP answers an
// unknown tool (interface 12's CALL-10).
var ErrUnknownTool = errors.New("unknown tool")

// ErrBusy is a bot of which as many requests wait as the place lets (Awaiting).
var ErrBusy = errors.New("too many of the bot's requests wait")

// UnknownToolCode is the JSON-RPC code MCP answers a call of an unknown tool with (CALL-10).
const UnknownToolCode = jsonrpc.CodeInvalidParams

// Sink holds the controller-mode tools a place's client serves: at a PC, the daemon, which hands each call
// to its owner's client over interface 12 (ADR 0061). Neither method decides a permission. Of a request by a
// way CallRun tells each the run.
type Sink interface {
	// ControllerTools is the list of MCP tools bot's controller-mode entry tool offers, empty where the client
	// gave none. It answers ErrUnknown where the place holds no bot of bot's name and uid, or the bot
	// declares no controller-mode entry of that name.
	ControllerTools(ctx context.Context, bot Bot, tool string) ([]daemon.Tool, error)
	// CallControllerTool holds one call of the MCP tool name until it ends, and answers how it ended: the
	// client's answer, or a tool error (CALL-7, CALL-8). It answers ErrUnknownTool for a name absent
	// from the list (CALL-10), and ErrUnknown as ControllerTools does.
	CallControllerTool(ctx context.Context, bot Bot, tool, name string, arguments json.RawMessage) (daemon.ToolAnswer, error)
}

// Instructed is a Sink that also has words for the harness about an entry: the server's instructions
// MCP's initialize answers (DMN-9).
type Instructed interface {
	// ControllerInstructions answers the instructions of bot's controller-mode entry tool, empty for none.
	// It answers ErrUnknown as ControllerTools does.
	ControllerInstructions(ctx context.Context, bot Bot, tool string) (string, error)
}

// Explaining is a Sink whose list may lack for a while a tool that it listed before, which a harness still calls.
type Explaining interface {
	// ExplainUnlisted answers a call of name, which bot's list lacks now, and false where the tool is unknown.
	ExplainUnlisted(ctx context.Context, bot Bot, tool, name string) (daemon.ToolAnswer, bool)
}

// Awaiting is a Sink that may learn of a bot's task later than the bot's first request.
type Awaiting interface {
	// AwaitTask returns once the sink knows of the task bot has in hand, or that it has none. It answers
	// ErrBusy where too many of the bot's requests wait already, and ctx's error where that ends first.
	AwaitTask(ctx context.Context, bot Bot) error
}

// ControllerConfig is what a Controller serves under.
type ControllerConfig struct {
	// Sink takes the calls.
	Sink Sink
	// AlwaysLoaded names the tools a harness that defers its tools is asked to send with every request
	// all the same, by the _meta Claude Code reads (anthropic/alwaysLoad).
	AlwaysLoaded []string
	// SigningKey signs the tool tokens Controller issues, a P-256 key. A key made at each start voids the
	// tokens of the start before, which the place issues again (interface 7's TOK-1).
	SigningKey *ecdsa.PrivateKey
	// Now is the clock. Nil is time.Now.
	Now func() time.Time
	// TokenLife is a tool token's life, at least a second. Zero, or above an hour, is an hour.
	TokenLife time.Duration
	// Warming is how long after NewController a token that does not verify is answered to try again later,
	// rather than as invalid: a place that signs with a new key at each start needs that long to issue
	// its bots new tokens. Zero answers it as invalid from the start.
	Warming time.Duration
	// BotBurst and BotEvery are each bot's limit on the surface. Zero is 120 calls, one back every half
	// second, as Proxy's.
	BotBurst int
	BotEvery time.Duration
	// Log takes Controller's failures, never a token, a call's arguments or an answer (DMN-9). Nil discards
	// them.
	Log *slog.Logger
}

// Controller is the tool surface of a place's controller-mode tools, whose server is the place's own client: it
// answers MCP's initialize, tools/list and tools/call itself, over MCP's Streamable HTTP transport at
// interface 8's tool paths, and hands each call to its Sink (interface 12's DMN-9). The bot a call is
// of is the one its tool token names, never a value the request names (CALL-2).
type Controller struct {
	cfg    ControllerConfig
	tokens *tokens
	bots   *limits
	ways   ways
	// started is when the Controller was made, which Warming counts from.
	started time.Time
	// unserved holds each Bot's uid and tool already logged as one the MCP library does not take.
	unserved sync.Map
}

// NewController returns the Controller under cfg.
func NewController(cfg ControllerConfig) (*Controller, error) {
	switch {
	case cfg.Sink == nil || cfg.SigningKey == nil:
		return nil, errors.New("a controller-mode tool surface needs its sink and its signing key")
	case cfg.SigningKey.Curve != elliptic.P256():
		return nil, errors.New("the signing key is not a P-256 key, as ES256 signs with")
	case cfg.TokenLife < 0 || cfg.TokenLife > 0 && cfg.TokenLife < time.Second:
		return nil, errors.New("a tool token lives at least a second")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.TokenLife == 0 || cfg.TokenLife > toolproxy.MaxTokenLife {
		cfg.TokenLife = toolproxy.MaxTokenLife
	}
	if cfg.BotBurst <= 0 || cfg.BotEvery <= 0 {
		cfg.BotBurst, cfg.BotEvery = 120, 500*time.Millisecond
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Controller{
		cfg: cfg, tokens: &tokens{signing: cfg.SigningKey},
		bots: &limits{burst: cfg.BotBurst, every: cfg.BotEvery}, started: cfg.Now(),
	}, nil
}

// warmingRetry is the longest wait, in seconds, a warming Controller asks of a caller.
const warmingRetry = 30

// Issue signs a tool token of bot's controller-mode entry tool, and answers it with its life. It answers
// ErrUnknown where the sink holds no such bot or entry.
func (g *Controller) Issue(ctx context.Context, bot Bot, tool string) (string, time.Duration, error) {
	if _, err := g.cfg.Sink.ControllerTools(ctx, bot, tool); err != nil {
		return "", 0, err
	}
	token, err := g.tokens.issue(bot, tool, "", g.cfg.Now(), g.cfg.TokenLife)
	return token, g.cfg.TokenLife, err
}

// IssueOf is Issue of a token of bot's way, which it opens for run where it is not open (interface 7's
// WAY-1). The token is taken until EndWay or EndWays ends the way, and by no Controller made after this
// one. The run is its controller's name of it, empty for none, and a way stays of the one it was opened
// for: ErrOtherRun answers another.
func (g *Controller) IssueOf(ctx context.Context, bot Bot, tool, way, run string) (string, time.Duration, error) {
	if _, err := g.cfg.Sink.ControllerTools(ctx, bot, tool); err != nil {
		return "", 0, err
	}
	now := g.cfg.Now()
	opening, err := g.ways.extend(bot.UID, way, run, now, now.Add(g.cfg.TokenLife))
	if err != nil {
		return "", 0, err
	}
	token, err := g.tokens.issue(bot, tool, opening, now, g.cfg.TokenLife)
	return token, g.cfg.TokenLife, err
}

// IssueOpen is IssueOf by the one way bot has open. It opens none and keeps none open: the token ends with
// the last one IssueOf answered of the way at the latest. It answers ErrNoWay where bot has not one way open.
func (g *Controller) IssueOpen(ctx context.Context, bot Bot, tool string) (string, time.Duration, error) {
	if _, err := g.cfg.Sink.ControllerTools(ctx, bot, tool); err != nil {
		return "", 0, err
	}
	now := g.cfg.Now()
	open, ok := g.ways.only(bot.UID, now)
	if !ok {
		return "", 0, ErrNoWay
	}
	life := min(g.cfg.TokenLife, open.until.Sub(now))
	token, err := g.tokens.issue(bot, tool, open.opening, now, life)
	return token, life, err
}

// AtWay is whether the bot of uid has one way open, and no other.
func (g *Controller) AtWay(uid string) bool {
	_, ok := g.ways.only(uid, g.cfg.Now())
	return ok
}

// EndWay ends the way of the bot of uid, whose tokens are refused from then on. A call made before is
// answered. It does nothing where the way is not open.
func (g *Controller) EndWay(uid, way string) { g.ways.end(uid, way) }

// EndWays ends every way of the bot of uid, as EndWay.
func (g *Controller) EndWays(uid string) { g.ways.endAll(uid) }

// EndRun ends each way of the bot of uid that is open for run, as EndWay, and answers whether one was.
func (g *Controller) EndRun(uid, run string) bool { return g.ways.endRun(uid, run, g.cfg.Now()) }

// RunOf is the run the bot of uid is at, by its open ways: none's name where they name none, and false
// where they are of several, or some of one and some of none.
func (g *Controller) RunOf(uid string) (run string, ok bool) { return g.ways.runOf(uid, g.cfg.Now()) }

// wayKey is the context key of the callWay of a call.
type wayKey struct{}

// callWay is how a call came: whether by a way, the run that way is of, and when.
type callWay struct {
	run   string
	open  bool
	began time.Time
}

// CallRun is the run the way of a request a Sink is asked for is of, as IssueOf was told it, empty for one of
// none, and whether the request came by a way at all.
func CallRun(ctx context.Context) (run string, way bool) {
	by, _ := ctx.Value(wayKey{}).(callWay)
	return by.run, by.open
}

// CallBegan is when the request a Sink is asked for came, which a place's proxy waits for a bounded time from, and
// the zero time of no request.
func CallBegan(ctx context.Context) time.Time {
	by, _ := ctx.Value(wayKey{}).(callWay)
	return by.began
}

// Surface serves the tool surface at interface 8's tool paths.
func (g *Controller) Surface() http.Handler {
	return g.recovering(func(w http.ResponseWriter, r *http.Request) {
		name, below := strings.CutPrefix(r.URL.EscapedPath(), toolproxy.ToolsPath)
		if !below || !toolproxy.IsToolName(name) {
			writeError(w, http.StatusNotFound, toolproxy.CodeNotFound, "the tool surface serves no such call")
			return
		}
		g.serve(w, r, name)
	})
}

// Socket serves the tool surface of the controller-mode entry tool alone, at the root of a socket of its
// own, which a workspace reaches with no network (interface 8's CTRL-2): its MCP endpoint is "/",
// and any other path is answered 404.
func (g *Controller) Socket(tool string) http.Handler {
	return g.recovering(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/" || !toolproxy.IsToolName(tool) {
			writeError(w, http.StatusNotFound, toolproxy.CodeNotFound, "the tool's socket serves its root alone")
			return
		}
		g.serve(w, r, tool)
	})
}

// recovering answers a panic of serve as a failure of the surface's own.
func (g *Controller) recovering(serve http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler { //nolint:errorlint // the sentinel is compared, as net/http does
					panic(v)
				}
				g.cfg.Log.Error("the controller-mode tool surface failed a request", "panic", v)
				writeError(w, http.StatusInternalServerError, toolproxy.CodeTemporarilyUnavailable, "the surface failed")
			}
		}()
		serve(w, r)
	})
}

// serve answers one MCP request of the tool name, as the bot its token names (CALL-2).
func (g *Controller) serve(w http.ResponseWriter, r *http.Request, name string) {
	now := g.cfg.Now()
	bearer := toolproxy.BearerToken(r.Header.Get(toolproxy.HeaderAuthorization))
	bot, named, way, err := g.tokens.verify(bearer, now)
	if err != nil {
		if left := g.cfg.Warming - now.Sub(g.started); bearer != "" && left > 0 {
			w.Header().Set(toolproxy.HeaderRetryAfter, strconv.Itoa(min(warmingRetry, int(left/time.Second)+1)))
			writeError(w, http.StatusServiceUnavailable, toolproxy.CodeTemporarilyUnavailable,
				"the tool is starting again and this token is from before: try again shortly")
			return
		}
		refuseToken(w, "the tool token is missing, invalid or expired")
		return
	}
	run, open := g.ways.has(bot.UID, way)
	if way != "" && !open {
		refuseToken(w, "the token's way has ended")
		return
	}
	if named != name {
		writeError(w, http.StatusForbidden, toolproxy.CodeForbidden, "the token is for another tool")
		return
	}
	by := callWay{run: run, open: way != "", began: time.Now()}
	r = r.WithContext(context.WithValue(r.Context(), wayKey{}, by))
	list, err := g.cfg.Sink.ControllerTools(r.Context(), bot, name)
	switch {
	case errors.Is(err, ErrUnknown):
		writeError(w, http.StatusForbidden, toolproxy.CodeForbidden, "the token's bot no longer declares the tool")
		return
	case err != nil:
		g.cfg.Log.Warn("the controller-mode tools could not be read", "bot", bot.Name, "tool", name, "error", err)
		writeError(w, http.StatusServiceUnavailable, toolproxy.CodeTemporarilyUnavailable, "the place's tools cannot be read now")
		return
	}
	if !g.bots.allow(bot.UID, now) {
		w.Header().Set(toolproxy.HeaderRetryAfter, strconv.Itoa(g.bots.retryAfter()))
		writeError(w, http.StatusTooManyRequests, toolproxy.CodeTemporarilyUnavailable, "the bot's limit is reached")
		return
	}
	if sink, ok := g.cfg.Sink.(Awaiting); ok {
		// Its body is not read yet, so a caller that offered it alone has made no call.
		if err := sink.AwaitTask(r.Context(), bot); errors.Is(err, ErrBusy) {
			w.Header().Set(toolproxy.HeaderRetryAfter, "1")
			writeError(w, http.StatusTooManyRequests, toolproxy.CodeTemporarilyUnavailable, "too many of the bot's requests wait")
			return
		} else if err != nil {
			return // the caller is gone
		}
		// The way may have ended while the call waited.
		if _, open := g.ways.has(bot.UID, way); way != "" && !open {
			refuseToken(w, "the token's way has ended")
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, toolproxy.MaxRequestBody)
	server := g.server(bot, name, way, by, list, g.instructions(r.Context(), bot, name))
	mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}).ServeHTTP(w, r)
}

// refuseToken answers a request whose token is not taken (CALL-2).
func refuseToken(w http.ResponseWriter, why string) {
	w.Header().Set(toolproxy.HeaderAuthenticate, `Bearer error="invalid_token"`)
	writeError(w, http.StatusUnauthorized, toolproxy.CodeInvalidToken, why)
}

// instructions is what an Instructed sink says of bot's entry tool, read for each request, so a change is
// told from the harness's next initialize. A failure answers none: the tools are served without them.
func (g *Controller) instructions(ctx context.Context, bot Bot, tool string) string {
	sink, ok := g.cfg.Sink.(Instructed)
	if !ok {
		return ""
	}
	said, err := sink.ControllerInstructions(ctx, bot, tool)
	if err != nil {
		g.cfg.Log.Warn("the controller-mode entry's instructions could not be read", "bot", bot.Name, "tool", tool, "error", err)
		return ""
	}
	return said
}

// errWayEnded answers a call whose way ended before it was made, as while its body was still coming.
var errWayEnded = errors.New("the token's way has ended")

// server is the MCP server of one request: list's tools, each call handed to the sink as bot's, as by came,
// while way, where the token is of one, is open.
func (g *Controller) server(bot Bot, tool, way string, by callWay, list []daemon.Tool, instructions string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "garam-tools", Version: "1"},
		&mcp.ServerOptions{Instructions: instructions})
	if sink, ok := g.cfg.Sink.(Explaining); ok {
		server.AddReceivingMiddleware(explaining(list, func(ctx context.Context, name string) (daemon.ToolAnswer, bool) {
			return sink.ExplainUnlisted(context.WithValue(ctx, wayKey{}, by), bot, tool, name)
		}))
	}
	for _, t := range list {
		offered := &mcp.Tool{Name: t.Name, Title: t.Title, Description: t.Description, InputSchema: t.InputSchema}
		if slices.Contains(g.cfg.AlwaysLoaded, t.Name) {
			offered.Meta = mcp.Meta{"anthropic/alwaysLoad": true}
		}
		if len(t.Annotations) > 0 {
			var annotations mcp.ToolAnnotations
			if json.Unmarshal(t.Annotations, &annotations) == nil {
				offered.Annotations = &annotations
			}
		}
		err := addTool(server, offered, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			arguments := req.Params.Arguments
			if len(arguments) == 0 {
				arguments = json.RawMessage(`{}`)
			}
			if way != "" {
				if _, open := g.ways.has(bot.UID, way); !open {
					return nil, errWayEnded
				}
			}
			ctx = context.WithValue(ctx, wayKey{}, by)
			answer, err := g.cfg.Sink.CallControllerTool(ctx, bot, tool, req.Params.Name, arguments)
			switch {
			case errors.Is(err, ErrUnknownTool):
				return nil, &jsonrpc.Error{Code: UnknownToolCode, Message: "unknown tool " + strconv.Quote(req.Params.Name)}
			case err != nil:
				return nil, err
			}
			return result(answer), nil
		})
		if err != nil {
			if _, told := g.unserved.LoadOrStore(bot.UID+" "+t.Name, struct{}{}); !told {
				g.cfg.Log.Warn("a controller-mode tool is not served", "bot", bot.Name, "tool", t.Name, "error", err)
			}
		}
	}
	return server
}

// explaining answers a call of a tool that list lacks with what explain says of it, and leaves one it says nothing
// of to the library, which answers that it is unknown.
func explaining(list []daemon.Tool, explain func(ctx context.Context, name string) (daemon.ToolAnswer, bool)) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if ok && !slices.ContainsFunc(list, func(t daemon.Tool) bool { return t.Name == call.Params.Name }) {
				if answer, known := explain(ctx, call.Params.Name); known {
					return result(answer), nil
				}
			}
			return next(ctx, method, req)
		}
	}
}

// addTool adds tool to server, or answers why the library takes it from nobody: it panics at a schema it does
// not take, which another's server may have written, and the bot's other tools are not to go with that one.
func addTool(server *mcp.Server, tool *mcp.Tool, handler mcp.ToolHandler) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%v", v)
		}
	}()
	server.AddTool(tool, handler)
	return nil
}

// result is answer as MCP's CallToolResult, its content passed as given. A block MCP does not take
// becomes a tool error, so the harness's model reads why.
func result(answer daemon.ToolAnswer) *mcp.CallToolResult {
	data, err := json.Marshal(answer)
	var got mcp.CallToolResult
	if err == nil {
		err = json.Unmarshal(data, &got)
	}
	if err != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{
			Text: "invalid_answer: the client's answer holds content MCP does not take",
		}}}
	}
	return &got
}
