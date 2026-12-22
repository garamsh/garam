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

// ServiceIssuer is a place's binding of the routes its workspaces reach a declared service by (bot ADR
// 0108): the egress gateway puts the bot's token for the service in place of each route's placeholder.
type ServiceIssuer interface {
	// ServiceRoutes answers a binding for each of services the place reaches by a route now, and none
	// for another: a service without one is unavailable to the Bot. A place that may not list its routes
	// answers an error that is ErrServicesUnreadable.
	ServiceRoutes(ctx context.Context, services []string) ([]workspace.SecretBinding, error)
}

// ErrServicesUnreadable is a ServiceRoutes answer of a place that may not list its routes, which it binds
// none for: the Bot's services are unavailable, and the Bot's ServicesAvailable condition says why.
var ErrServicesUnreadable = errors.New("the place cannot list its routes, so it binds no service")

// serviceRoutes answers what the place's issuer binds for the Bot's declared services, and none where it
// has no issuer. A place that cannot list its routes binds none, and says so in the log.
func (s *service) serviceRoutes(ctx context.Context, place Place, bot Bot, declared Declared) ([]workspace.SecretBinding, error) {
	issuer := place.services()
	if issuer == nil || len(declared.Services) == 0 {
		return nil, nil
	}
	bound, err := issuer.ServiceRoutes(ctx, declared.Services)
	if errors.Is(err, ErrServicesUnreadable) {
		s.cfg.Log.Warn("the place binds no route for the Bot's services: it cannot list its routes",
			"namespace", bot.Namespace, "bot", bot.Name, "services", declared.Services, "error", err)
		return nil, nil
	}
	return bound, err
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
}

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
