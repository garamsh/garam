package egressroute

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"sigs.k8s.io/controller-runtime/pkg/client"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// keyLife is how long a workspace keeps a route's placeholder before it asks again: the most TOK-1
// allows, since the place may bind another route meanwhile.
const keyLife = 3600

// Issuer is a place's binding of the cluster's model routes by name (operator ADR 0120): a Bot's
// workspace binds each model route its accounts name, and reaches its model by the first of them the
// cluster holds ready. It reads the routes at each call, so a route registered, made ready or removed
// reaches the next call.
type Issuer struct {
	Routes Lister
	// Connections reads the routes a service is reached by. Nil, no service has a route.
	Connections ConnectionLister
}

// ConnectionLister reads the names of the routes backed by a connection, as ConnectionRoutes does.
type ConnectionLister interface {
	ConnectionRoutes(ctx context.Context) ([]string, error)
}

// Lister reads the cluster's routes as List does.
type Lister interface {
	Routes(ctx context.Context) ([]connection.Route, error)
}

// Reader is a Lister over a client of the API server.
type Reader struct {
	client.Reader
}

// Routes lists the cluster's routes through r.
func (r Reader) Routes(ctx context.Context) ([]connection.Route, error) { return List(ctx, r.Reader) }

// ConnectionRoutes lists the connection-backed routes through r.
func (r Reader) ConnectionRoutes(ctx context.Context) ([]string, error) {
	return ConnectionRoutes(ctx, r.Reader)
}

var (
	_ workspaceaccess.ModelIssuer   = Issuer{}
	_ workspaceaccess.ServiceIssuer = Issuer{}
)

// ServiceRoutes answers a binding for each of services that is the name of a connection-backed route of
// the cluster, Ready or not, in the order services names them: the workspace sends the route's placeholder
// where the service's client sends a token, and the egress gateway puts in its place the token the
// cluster's token broker obtains for the bot (bot ADR 0108). A service with no such route has no
// binding, and a cluster whose routes cannot be listed answers workspaceaccess.ErrServicesUnreadable.
func (i Issuer) ServiceRoutes(ctx context.Context, services []string) ([]workspace.SecretBinding, error) {
	if i.Connections == nil || len(services) == 0 {
		return nil, nil
	}
	names, err := i.Connections.ConnectionRoutes(ctx)
	switch {
	case errors.Is(err, ErrUnreadable):
		return nil, fmt.Errorf("%w: %w", workspaceaccess.ErrServicesUnreadable, err)
	case err != nil:
		return nil, err
	}
	var bindings []workspace.SecretBinding
	for _, service := range services {
		if slices.Contains(names, service) && !slices.ContainsFunc(bindings, func(b workspace.SecretBinding) bool { return b.Secret == service }) {
			bindings = append(bindings, workspace.SecretBinding{Placeholder: Placeholder(service), Secret: service})
		}
	}
	return bindings, nil
}

// ModelRoutes answers a binding for each of accounts that is a model route of the cluster, in the
// order accounts names them, or for every model route of the cluster, by name, where accounts is empty
// (interface 1 ACCT-1), at most workspace.MaxSecretBindings; and the first of them whose Ready
// condition is True. A cluster whose routes cannot be listed binds none.
func (i Issuer) ModelRoutes(ctx context.Context, accounts []string) ([]workspace.SecretBinding, string, error) {
	routes, err := i.Routes.Routes(ctx)
	switch {
	case errors.Is(err, ErrUnreadable):
		return nil, "", nil
	case err != nil:
		return nil, "", err
	}
	models := make(map[string]connection.Route, len(routes))
	names := make([]string, 0, len(routes))
	for _, r := range routes {
		if r.LLM != nil {
			models[r.Name] = r
			names = append(names, r.Name)
		}
	}
	if len(accounts) > 0 {
		names = accounts
	}
	var bindings []workspace.SecretBinding
	ready := ""
	for _, name := range names {
		route, ok := models[name]
		if !ok || slices.ContainsFunc(bindings, func(b workspace.SecretBinding) bool { return b.Secret == name }) {
			continue
		}
		if len(bindings) == workspace.MaxSecretBindings {
			break
		}
		bindings = append(bindings, workspace.SecretBinding{Placeholder: Placeholder(name), Secret: name})
		if ready == "" && route.Ready.Status == connection.RouteReadyTrue {
			ready = name
		}
	}
	return bindings, ready, nil
}

// ModelKey answers route's placeholder, which is no secret: the gateway's listener puts the route's key
// in its place.
func (Issuer) ModelKey(_ context.Context, _ workspaceaccess.Bot, _, route string) (access.Token, error) {
	return access.Token{Token: Placeholder(route), ExpiresIn: keyLife}, nil
}
