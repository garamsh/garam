package sandboxworkspace

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// boundTo returns the test spec with a binding of each route under the route's own placeholder.
func boundTo(routes ...string) v1alpha1.Spec {
	spec := testSpec()
	for _, r := range routes {
		spec.SecretBindings = append(spec.SecretBindings, v1alpha1.SecretBinding{Placeholder: routePlaceholder(r), Secret: r})
	}

	return spec
}

// policyOf returns the EgressPolicy of the workspace's name, or nil where there is none.
func policyOf(t *testing.T, f *fakeCluster, name string) *unstructured.Unstructured {
	t.Helper()
	obj, err := f.dynamic.Tracker().Get(egressPolicies, testNamespace, name)
	if err != nil {
		return nil
	}

	return obj.(*unstructured.Unstructured)
}

func routesOf(t *testing.T, policy *unstructured.Unstructured) []string {
	t.Helper()
	routes, _, err := unstructured.NestedStringSlice(policy.Object, "spec", "routes")
	require.NoError(t, err)

	return routes
}

func TestCreate_ABoundRouteIsNamedInTheSandboxsEgressPolicy(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", boundTo("anthropic", "openai"))
	require.NoError(t, err)

	policy := policyOf(t, f, "ws")
	require.NotNil(t, policy, "the Sandbox has an egress policy")
	assert.Equal(t, []string{"anthropic", "openai"}, routesOf(t, policy))
	sandbox := f.sandbox(t, "ws")
	owners := policy.GetOwnerReferences()
	require.Len(t, owners, 1, "the Sandbox owns the policy, so deleting it deletes the policy")
	assert.Equal(t, "Sandbox", owners[0].Kind)
	assert.Equal(t, sandbox.GetUID(), owners[0].UID)
	annotations, _, err := unstructured.NestedStringMap(sandbox.Object, "spec", "podTemplate", "metadata", "annotations")
	require.NoError(t, err)
	assert.Equal(t, "ws", annotations[annotationEgressPolicy], "the Pod names its policy")
}

func TestCreate_ASandboxBindingNoRouteHasNoEgressPolicy(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)

	assert.Nil(t, policyOf(t, f, "ws"))
	annotations, _, err := unstructured.NestedStringMap(f.sandbox(t, "ws").Object, "spec", "podTemplate", "metadata", "annotations")
	require.NoError(t, err)
	assert.NotContains(t, annotations, annotationEgressPolicy)
}

func TestCreate_AReplaceRenamesThePolicysRoutesAndOneBindingNoneDeletesIt(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", boundTo("anthropic"))
	require.NoError(t, err)

	_, created, err := p.Create(t.Context(), "ws", boundTo("openai"))
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, []string{"openai"}, routesOf(t, policyOf(t, f, "ws")), "the replace names the new route alone")

	_, _, err = p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	assert.Nil(t, policyOf(t, f, "ws"), "a workspace that binds no route leaves by no policy")
}

func TestCreate_TheSameSpecWritesAPolicyAFailedCreateLeftUnwritten(t *testing.T) {
	p, f := newTestProvider(t)
	spec := boundTo("anthropic")
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	require.NoError(t, f.dynamic.Tracker().Delete(egressPolicies, testNamespace, "ws"))

	_, created, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.False(t, created)
	require.NotNil(t, policyOf(t, f, "ws"))
	assert.Equal(t, []string{"anthropic"}, routesOf(t, policyOf(t, f, "ws")))
}

func hostsOf(t *testing.T, policy *unstructured.Unstructured) []string {
	t.Helper()
	hosts, _, err := unstructured.NestedStringSlice(policy.Object, "spec", "hosts")
	require.NoError(t, err)

	return hosts
}

func TestCreate_AGatewayHostIsNamedInTheSandboxsEgressPolicy(t *testing.T) {
	p, f := newTestProvider(t)
	spec := boundTo("anthropic")
	spec.GatewayHosts = []string{"garam-tool-proxy.tools.svc:443"}
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)

	policy := policyOf(t, f, "ws")
	require.NotNil(t, policy)
	assert.Equal(t, []string{"garam-tool-proxy.tools.svc:443"}, hostsOf(t, policy))
	assert.Equal(t, []string{"anthropic"}, routesOf(t, policy), "the routes stay beside the hosts")
}

func TestCreate_AGatewayHostAloneMakesAPolicyTheSandboxsPodNames(t *testing.T) {
	p, f := newTestProvider(t)
	spec := testSpec()
	spec.GatewayHosts = []string{"garam-tool-proxy.tools.svc:8443"}
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)

	policy := policyOf(t, f, "ws")
	require.NotNil(t, policy, "hosts alone are a policy")
	assert.Equal(t, []string{"garam-tool-proxy.tools.svc:8443"}, hostsOf(t, policy))
	annotations, _, err := unstructured.NestedStringMap(f.sandbox(t, "ws").Object, "spec", "podTemplate", "metadata", "annotations")
	require.NoError(t, err)
	assert.Equal(t, "ws", annotations[annotationEgressPolicy])
}

func TestCreate_AReplaceRewritesThePolicysHostsAndNoneDeletesIt(t *testing.T) {
	p, f := newTestProvider(t)
	spec := testSpec()
	spec.GatewayHosts = []string{"a.tools.svc:443"}
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)

	spec.GatewayHosts = []string{"b.tools.svc:443"}
	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.Equal(t, []string{"b.tools.svc:443"}, hostsOf(t, policyOf(t, f, "ws")))

	_, _, err = p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	assert.Nil(t, policyOf(t, f, "ws"), "a workspace with no route and no host leaves by no policy")
}

func TestCreate_AWorkspaceWithoutGatewayHostsHasNoHostsMember(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", boundTo("anthropic"))
	require.NoError(t, err)

	_, found, err := unstructured.NestedFieldNoCopy(policyOf(t, f, "ws").Object, "spec", "hosts")
	require.NoError(t, err)
	assert.False(t, found)
}
