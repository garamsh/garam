package modelprovider

import (
	"context"
	"errors"
	"slices"

	"sigs.k8s.io/controller-runtime/pkg/client"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// keyLife is how long a workspace keeps a provider's placeholder before it asks again: the most TOK-1
// allows, since the place may bind another provider meanwhile.
const keyLife = 3600

// Issuer is a place's binding of the cluster's model providers by name (operator ADR 0120): a Bot's
// workspace binds each one its accounts name, and reaches its model by the first of them the cluster
// holds ready. It reads the providers at each call, so one registered, made ready or removed reaches
// the next call.
type Issuer struct {
	Providers Lister
}

// Lister reads the cluster's model providers as List does.
type Lister interface {
	Routes(ctx context.Context) ([]connection.Route, error)
}

// Reader is a Lister over a client of the API server.
type Reader struct {
	client.Reader
}

// Routes lists the cluster's model providers through r.
func (r Reader) Routes(ctx context.Context) ([]connection.Route, error) { return List(ctx, r.Reader) }

var (
	_ workspaceaccess.ModelIssuer   = Issuer{}
	_ workspaceaccess.ProviderNames = Issuer{}
)

// ProviderNames answers the name of every model provider of the cluster, and none where they cannot be
// listed: a workspace then binds none, so no name of it is taken.
func (i Issuer) ProviderNames(ctx context.Context) ([]string, error) {
	providers, err := i.Providers.Routes(ctx)
	switch {
	case errors.Is(err, ErrUnreadable):
		return nil, nil
	case err != nil:
		return nil, err
	}
	names := make([]string, 0, len(providers))
	for _, p := range providers {
		names = append(names, p.Name)
	}
	return names, nil
}

// ModelRoutes answers a binding for each of accounts that is a model provider of the cluster, in the
// order accounts names them, or for every one of the cluster, by name, where accounts is empty
// (interface 1 ACCT-1), at most workspace.MaxSecretBindings; and the first of them whose Ready
// condition is True. A cluster whose providers cannot be listed binds none.
func (i Issuer) ModelRoutes(ctx context.Context, accounts []string) ([]workspace.SecretBinding, string, error) {
	providers, err := i.Providers.Routes(ctx)
	switch {
	case errors.Is(err, ErrUnreadable):
		return nil, "", nil
	case err != nil:
		return nil, "", err
	}
	held := make(map[string]connection.Route, len(providers))
	names := make([]string, 0, len(providers))
	for _, p := range providers {
		held[p.Name] = p
		names = append(names, p.Name)
	}
	if len(accounts) > 0 {
		names = accounts
	}
	var bindings []workspace.SecretBinding
	ready := ""
	for _, name := range names {
		provider, ok := held[name]
		if !ok || slices.ContainsFunc(bindings, func(b workspace.SecretBinding) bool { return b.Secret == name }) {
			continue
		}
		if len(bindings) == workspace.MaxSecretBindings {
			break
		}
		bindings = append(bindings, workspace.SecretBinding{Placeholder: Placeholder(name), Secret: name})
		if ready == "" && provider.Ready.Status == connection.RouteReadyTrue {
			ready = name
		}
	}
	return bindings, ready, nil
}

// ModelKey answers route's placeholder, which is no secret: the gateway's listener puts the provider's
// key in its place.
func (Issuer) ModelKey(_ context.Context, _ workspaceaccess.Bot, _, route string) (access.Token, error) {
	return access.Token{Token: Placeholder(route), ExpiresIn: keyLife}, nil
}
