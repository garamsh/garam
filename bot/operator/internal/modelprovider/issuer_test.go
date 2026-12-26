package modelprovider_test

import (
	"context"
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
	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// anthropic is the model provider most cases bind.
const (
	anthropic    = "anthropic"
	openai       = "openai"
	sandboxGroup = "sandbox.garam.sh"
)

var (
	providerKind = schema.GroupVersionKind{Group: sandboxGroup, Version: "v1alpha1", Kind: "ModelProvider"}
	forbidden    = apierrors.NewForbidden(schema.GroupResource{Group: sandboxGroup, Resource: "modelproviders"}, "", nil)
)

// provider is a ModelProvider named name, with its Ready condition where ready is not empty.
func provider(name, ready string) client.Object {
	p := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"provider": anthropic, "host": name + ".example", "allowedModels": []any{"claude-sonnet"},
		"secretRef": map[string]any{"name": name, "key": "key"},
	}}}
	if ready != "" {
		p.Object["status"] = map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": ready}}}
	}
	p.SetGroupVersionKind(providerKind)
	p.SetName(name)
	return p
}

// cluster is an issuer over the cluster's providers, read through the API server's error where err is set.
func cluster(t *testing.T, err error, providers ...client.Object) modelprovider.Issuer {
	t.Helper()
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(providerKind, meta.RESTScopeRoot)
	builder := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithRESTMapper(mapper).WithObjects(providers...)
	if err != nil {
		builder = builder.WithInterceptorFuncs(interceptor.Funcs{
			List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error { return err },
		})
	}
	return modelprovider.Issuer{Providers: modelprovider.Reader{Reader: builder.Build()}}
}

func binding(name string) workspace.SecretBinding {
	return workspace.SecretBinding{Placeholder: "{sandbox-route:" + name + "}", Secret: name}
}

func TestIssuer_BindsTheProvidersABotNamesAndTakesTheFirstReadyOne(t *testing.T) {
	issuer := cluster(t, nil, provider(anthropic, "False"), provider(openai, "True"), provider("spare", "True"))

	bindings, ready, err := issuer.ModelRoutes(t.Context(), []string{anthropic, "absent", openai, anthropic})

	require.NoError(t, err)
	assert.Equal(t, []workspace.SecretBinding{binding(anthropic), binding(openai)}, bindings,
		"each provider it names, once, in its order; not one the cluster lacks, nor one it does not name")
	assert.Equal(t, openai, ready, "ACCT-1: the first that is usable, past one whose key is missing")

	bindings, ready, err = issuer.ModelRoutes(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, []workspace.SecretBinding{binding(anthropic), binding(openai), binding("spare")}, bindings,
		"ACCT-1: no account named is every model provider of the place, by name")
	assert.Equal(t, openai, ready)

	_, ready, err = issuer.ModelRoutes(t.Context(), []string{anthropic})
	require.NoError(t, err)
	assert.Empty(t, ready, "a provider that is not ready is bound and not taken")
}

func TestIssuer_BindsNoneWhereTheProvidersCannotBeListed(t *testing.T) {
	issuer := cluster(t, forbidden, provider(anthropic, "True"))
	bindings, ready, err := issuer.ModelRoutes(t.Context(), nil)
	require.NoError(t, err, "a chart that grants no read binds no provider, and the Bot waits")
	assert.Empty(t, bindings)
	assert.Empty(t, ready)
	names, err := issuer.ProviderNames(t.Context())
	require.NoError(t, err)
	assert.Empty(t, names)

	down := cluster(t, apierrors.NewServiceUnavailable("down"), provider(anthropic, "True"))
	_, _, err = down.ModelRoutes(t.Context(), nil)
	assert.Error(t, err, "control: another failure is answered")
	_, err = down.ProviderNames(t.Context())
	assert.Error(t, err, "control: another failure is answered")
}

func TestIssuer_NamesEveryProviderReadyOrNot(t *testing.T) {
	names, err := cluster(t, nil, provider(openai, "True"), provider(anthropic, "False")).ProviderNames(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{anthropic, openai}, names)
}

func TestIssuer_AnswersTheProvidersPlaceholderAsItsKey(t *testing.T) {
	token, err := cluster(t, nil).ModelKey(t.Context(), workspaceaccess.Bot{Namespace: "bots", Name: "mira"}, "uid", anthropic)

	require.NoError(t, err)
	assert.Equal(t, "{sandbox-route:anthropic}", token.Token, "the placeholder the spec gives, which the gateway replaces")
	assert.Equal(t, int64(3600), token.ExpiresIn, "TOK-1: an hour at most")
}
