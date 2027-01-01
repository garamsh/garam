package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"time"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// ModelIssuer is a place's binding of the cluster's model routes by name (bot ADR 0096, operator ADR
// 0120): which routes a Bot's workspace binds, which of them its model is reached by now, and the key
// it sends, the placeholder the egress gateway's listener replaces with the route's own key (TOK-1).
type ModelIssuer interface {
	// ModelRoutes answers, for a Bot whose spec.agent.accounts is accounts, the bindings its
	// workspace's spec carries (interface 3 GATE-2), one for each of its routes the place holds, and
	// the first of them the gateway takes a request on now (interface 1 ACCT-1), "" where none is. A
	// session tokens call with none is answered waiting_for_gateway, and takes nothing from the Bot's
	// limit.
	ModelRoutes(ctx context.Context, accounts []string) ([]workspace.SecretBinding, string, error)
	// ModelKey answers bot's model key for route, to be asked again within an hour. uid is the Bot's
	// UID.
	ModelKey(ctx context.Context, bot Bot, uid, route string) (access.Token, error)
}

// modelRoutes answers what model's ModelRoutes does for the Bot declared, and none where its paidKeys is
// not true: a model route's key is a paid API key, which ACCT-2 keeps from such a Bot.
func modelRoutes(ctx context.Context, model ModelIssuer, declared Declared) ([]workspace.SecretBinding, string, error) {
	if !declared.PaidKeys {
		return nil, "", nil
	}

	return model.ModelRoutes(ctx, declared.Accounts)
}

// ToolIssuer is a place's tool proxy as the server reaches it: the tools the place holds available for a
// Bot (WS-1), the roots the proxy's certificate chains to (TRUST-1), and the Bot's tool tokens (TOK-1).
// A place with none answers a Bot that declares tools waiting_for_gateway.
type ToolIssuer interface {
	// Tools answers the tools the place holds available for the Bot of uid, as the place's own view of
	// it names them. A tool the place holds unavailable is absent. Where the place holds no view of the
	// Bot's tools yet, it answers an error that is ErrToolsNotKnown.
	Tools(ctx context.Context, bot Bot, uid string) ([]PlaceTool, error)
	// ToolTrust answers the roots the tool proxy's certificate chains to, PEM, and "" where the
	// workspace's system roots verify it.
	ToolTrust(ctx context.Context) (string, error)
	// ToolTokens answers a token for each of tools, each living an hour at most. subjects are the Bot's
	// own tokens for its federated tools, by tool name, which the proxy exchanges at each tool's issuer.
	ToolTokens(
		ctx context.Context, bot Bot, uid string, tools []PlaceTool, subjects map[string]string,
	) (map[string]access.Token, error)
}

// PlaceTool is a tool the place holds available for a Bot. Audience, where set, is the audience of the
// Bot's own token the session tokens call carries for it: the tool is federated (WS-1, TOK-1).
type PlaceTool struct {
	Name     string
	Audience string
	// Controller is a controller-mode tool the place serves itself, at the tool proxy's relay.
	Controller bool
}

// ControllerIssuer serves the controller-mode tools a place answers for itself, which its tool proxy
// relays to it (interface 8's CTRL-4), and issues their tokens (CTRL-1).
type ControllerIssuer interface {
	// Reserved answers the names of the entries the place serves every Bot itself. A tool a Bot declares
	// with a server under such a name is not reached.
	Reserved() []string
	// Served answers the controller-mode entries it serves bot now, declared or not.
	Served(ctx context.Context, bot Bot, uid string) ([]string, error)
	// Unread is whether it could not lately say what it serves bot, as before it has read the Bot since its
	// start. The session's tokens then stand a short while, so the workspace asks again soon rather than at
	// its next renewal.
	Unread(ctx context.Context, bot Bot, uid string) bool
	// ControllerToken is a token of bot's entry tool, for it alone.
	ControllerToken(ctx context.Context, bot Bot, uid, tool string) (access.Token, error)
	// WayToken is a ControllerToken of bot's way, which it opens for run where it is not open (WAY-1). It
	// answers a RetryError for a Bot that has as many open as it may, or whose run before may still be acted
	// for, ErrOtherRun for a way that is open for another run, and ErrRunOver for a run that stands no more.
	WayToken(ctx context.Context, bot Bot, uid, tool, way, run string) (access.Token, error)
	// EndWay ends the way, and EndWays every way, of the Bot of uid: their tokens are refused from then on
	// (WAY-2).
	EndWay(uid, way string)
	EndWays(uid string)
}

// ErrOtherRun is a way asked for as another run's than it was opened for.
var ErrOtherRun = fmt.Errorf("%w: the way is open for another run", errInvalid)

// ErrRunOver is a way asked for a run that its controller says stands no more.
var ErrRunOver = errors.New("the run the way is asked for has ended")

// ErrToolsNotKnown is a Tools answer for a Bot whose tools the place holds no view of yet: TOK-1 waits
// for it as for an issuer, answering waiting_for_gateway, and WS-1 answers no tool.
var ErrToolsNotKnown = fmt.Errorf("%w: the place holds no view of the Bot's tools yet", errWaitingForGateway)

// RetryError is an issuer's call its gateway refused for now, naming how long to wait. It is answered
// 503 with that wait as Retry-After.
type RetryError struct {
	Err  error
	Wait time.Duration
}

func (e RetryError) Error() string { return e.Err.Error() }

func (e RetryError) Unwrap() error { return e.Err }
