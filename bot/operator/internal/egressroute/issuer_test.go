package egressroute_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/egressroute"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// anthropic is the model route most cases bind.
const anthropic = "anthropic"

const (
	sandboxGroup = "sandbox.garam.sh"
	codehub      = "codehub"
)

var routeKind = schema.GroupVersionKind{Group: sandboxGroup, Version: "v1alpha1", Kind: "EgressRoute"}

// route is an EgressRoute named name, a model route where llm is set, with its Ready condition where
// ready is not empty.
func route(name string, llm bool, ready string) client.Object {
	spec := map[string]any{"hosts": []any{name + ".example"}, "secretRef": map[string]any{"name": name, "key": "key"}}
	if llm {
		spec["llm"] = map[string]any{"provider": anthropic, "allowedModels": []any{"claude-sonnet"}}
	}
	r := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	if ready != "" {
		r.Object["status"] = map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": ready}}}
	}
	r.SetGroupVersionKind(routeKind)
	r.SetName(name)
	return r
}

// cluster is a reader of the cluster's routes, through the API server's error where err is set.
func cluster(t *testing.T, err error, routes ...client.Object) egressroute.Issuer {
	t.Helper()
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(routeKind, meta.RESTScopeRoot)
	builder := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithRESTMapper(mapper).WithObjects(routes...)
	if err != nil {
		builder = builder.WithInterceptorFuncs(interceptor.Funcs{
			List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error { return err },
		})
	}
	return egressroute.Issuer{Routes: egressroute.Reader{Reader: builder.Build()}}
}

// connected is a route that names a connection of the cluster's token broker in place of a secret.
func connected(name string, llm bool, ready string) client.Object {
	r := route(name, llm, ready).(*unstructured.Unstructured)
	spec := r.Object["spec"].(map[string]any)
	delete(spec, "secretRef")
	spec["connection"] = name
	return r
}

func TestIssuer_BindsTheRouteOfAServiceOnlyWhereItIsBackedByAConnectionReadyOrNot(t *testing.T) {
	routes := []client.Object{
		connected(codehub, false, "True"), connected("wiki", false, "False"), route("secret-backed", false, "True"),
		connected("tickets", false, ""), connected(anthropic, true, "True"),
	}
	issuer := cluster(t, nil, routes...)
	issuer.Connections = egressroute.Reader{Reader: connectedReader(t, routes...)}

	bound, err := issuer.ServiceRoutes(t.Context(),
		[]string{"wiki", codehub, "secret-backed", "tickets", "absent", anthropic, codehub})

	require.NoError(t, err)
	assert.Equal(t, []workspace.SecretBinding{binding("wiki"), binding(codehub), binding("tickets")}, bound,
		"a route that names a connection, Ready or not so a brief NotReady keeps the workload, once: "+
			"not one that holds a Secret, is a model route or is absent")

	none, err := egressroute.Issuer{Routes: issuer.Routes}.ServiceRoutes(t.Context(), []string{codehub})
	require.NoError(t, err)
	assert.Empty(t, none, "a place that reads no connection routes binds no service")

	forbidden := apierrors.NewForbidden(schema.GroupResource{Group: sandboxGroup, Resource: "egressroutes"}, "", nil)
	_, err = egressroute.Issuer{Connections: failing{forbidden}}.ServiceRoutes(t.Context(), []string{codehub})
	assert.ErrorIs(t, err, workspaceaccess.ErrServicesUnreadable, "a chart that grants no read binds none, and says it cannot read")
	_, err = egressroute.Issuer{Connections: failing{apierrors.NewServiceUnavailable("down")}}.ServiceRoutes(t.Context(), []string{codehub})
	assert.Error(t, err, "control: another failure is answered")
}

// failing is a lister of connection routes that fails with err, wrapped as ConnectionRoutes wraps it.
type failing struct{ err error }

func (f failing) ConnectionRoutes(context.Context) ([]string, error) {
	if apierrors.IsForbidden(f.err) {
		return nil, fmt.Errorf("%w: %w", egressroute.ErrUnreadable, f.err)
	}
	return nil, f.err
}

func connectedReader(t *testing.T, routes ...client.Object) client.Reader {
	t.Helper()
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(routeKind, meta.RESTScopeRoot)
	return fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithRESTMapper(mapper).WithObjects(routes...).Build()
}

func binding(name string) workspace.SecretBinding {
	return workspace.SecretBinding{Placeholder: "{sandbox-route:" + name + "}", Secret: name}
}

func TestIssuer_BindsTheModelRoutesABotNamesAndTakesTheFirstReadyOne(t *testing.T) {
	issuer := cluster(t, nil, route(anthropic, true, "False"), route("openai", true, "True"),
		route("github", false, "True"), route("spare", true, "True"))

	bindings, ready, err := issuer.ModelRoutes(t.Context(), []string{anthropic, "github", "absent", "openai", anthropic})

	require.NoError(t, err)
	assert.Equal(t, []workspace.SecretBinding{binding(anthropic), binding("openai")}, bindings,
		"each model route it names, once, in its order; not an API route, a route the cluster lacks, or one it does not name")
	assert.Equal(t, "openai", ready, "ACCT-1: the first that is usable, past one whose key is missing")

	bindings, ready, err = issuer.ModelRoutes(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, []workspace.SecretBinding{binding(anthropic), binding("openai"), binding("spare")}, bindings,
		"ACCT-1: no account named is every model route of the place, by name")
	assert.Equal(t, "openai", ready)

	_, ready, err = issuer.ModelRoutes(t.Context(), []string{anthropic})
	require.NoError(t, err)
	assert.Empty(t, ready, "a route that is not ready is bound and not taken")
}

func TestIssuer_BindsNoneWhereTheRoutesCannotBeListed(t *testing.T) {
	forbidden := apierrors.NewForbidden(schema.GroupResource{Group: sandboxGroup, Resource: "egressroutes"}, "", nil)
	bindings, ready, err := cluster(t, forbidden, route(anthropic, true, "True")).ModelRoutes(t.Context(), nil)

	require.NoError(t, err, "a chart that grants no read binds no route, and the Bot waits")
	assert.Empty(t, bindings)
	assert.Empty(t, ready)

	_, _, err = cluster(t, apierrors.NewServiceUnavailable("down"), route(anthropic, true, "True")).ModelRoutes(t.Context(), nil)
	assert.Error(t, err, "control: another failure is answered")
}

func TestIssuer_AnswersTheRoutesPlaceholderAsItsKey(t *testing.T) {
	token, err := cluster(t, nil).ModelKey(t.Context(), workspaceaccess.Bot{Namespace: "bots", Name: "mira"}, "uid", anthropic)

	require.NoError(t, err)
	assert.Equal(t, "{sandbox-route:anthropic}", token.Token, "mvmd's RoutePlaceholder, which the gateway replaces")
	assert.Equal(t, int64(3600), token.ExpiresIn, "TOK-1: an hour at most")
}
