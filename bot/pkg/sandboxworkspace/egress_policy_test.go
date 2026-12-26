package sandboxworkspace

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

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
	assert.Equal(t, "ws", annotations[annotationEgressPolicy], "the Pod names the policy SetEgress may write later")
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

const (
	toolHost  = "garam-tool-proxy.tools.svc:443"
	namedHost = "example.org"
)

// codehub is an app connection the tests give a workspace.
var codehub = Connection{Name: "codehub", Hosts: []string{"hub.example"}, PathPrefix: "/git/"}

// specOfPolicy is the spec of the workspace's EgressPolicy.
func specOfPolicy(t *testing.T, f *fakeCluster, name string) map[string]any {
	t.Helper()
	policy := policyOf(t, f, name)
	require.NotNil(t, policy)
	spec, _, err := unstructured.NestedMap(policy.Object, "spec")
	require.NoError(t, err)

	return spec
}

// proxied is a spec that binds anthropic and reaches the tool proxy.
func proxied() v1alpha1.Spec {
	spec := boundTo("anthropic")
	spec.GatewayHosts = []string{toolHost}

	return spec
}

func TestSetEgress_NamesTheHostsTheInternetAndTheConnectionsBesideTheSpecs(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{
		Hosts: []string{namedHost, toolHost}, Internet: InternetOn, Connections: []Connection{codehub},
	}))

	assert.Equal(t, map[string]any{
		"routes": []any{"anthropic"}, "hosts": []any{toolHost, namedHost}, "internet": true,
		"connections": []any{map[string]any{"name": "codehub", "hosts": []any{"hub.example"}, "pathPrefix": "/git/"}},
	}, specOfPolicy(t, f, "ws"), "each host once, and no provider's own host among them")
	held, err := p.Connections(t.Context(), "ws")
	require.NoError(t, err)
	assert.Equal(t, []Connection{codehub}, held)
	assert.Equal(t, "{sandbox-route:codehub}", held[0].Placeholder())
}

func TestSetEgress_ChangesThePolicyAndLeavesTheSandboxAsItIs(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)
	before := f.sandbox(t, "ws")

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Internet: InternetOn}))
	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Hosts: []string{namedHost}}))
	_, created, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)

	assert.False(t, created)
	assert.Equal(t, before.Object, f.sandbox(t, "ws").Object, "the same Sandbox, template, mode and record")
}

func TestSetEgress_TheInternetIsTakenOffWhereItIsOffAndKeptWhereItIsHeld(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Internet: InternetHeld}))
	assert.NotContains(t, specOfPolicy(t, f, "ws"), "internet", "a new policy holds none to keep")
	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Internet: InternetOn}))
	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Internet: InternetHeld}))
	assert.Equal(t, true, specOfPolicy(t, f, "ws")["internet"])
	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{}))
	assert.NotContains(t, specOfPolicy(t, f, "ws"), "internet")
}

func TestSetEgress_TheSameEgressIsNotWrittenAgain(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)
	egress := Egress{Hosts: []string{namedHost}, Internet: InternetOn, Connections: []Connection{codehub}}
	require.NoError(t, p.SetEgress(t.Context(), "ws", egress))
	f.dynamic.ClearActions()

	require.NoError(t, p.SetEgress(t.Context(), "ws", egress))

	for _, action := range f.dynamic.Actions() {
		assert.Equal(t, "get", action.GetVerb(), "%s", action.GetResource().Resource)
	}
}

func TestCreate_AgainKeepsWhatSetEgressWroteAndChangesItsOwnFieldsAlone(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)
	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{
		Hosts: []string{namedHost}, Internet: InternetOn, Connections: []Connection{codehub},
	}))
	next := boundTo("openai")
	next.GatewayHosts = []string{"b.tools.svc:443"}

	_, _, err = p.Create(t.Context(), "ws", next)
	require.NoError(t, err)

	spec := specOfPolicy(t, f, "ws")
	assert.Equal(t, []any{"openai"}, spec["routes"])
	assert.Equal(t, []any{"b.tools.svc:443", namedHost}, spec["hosts"], "the old gateway host goes, and the named one stays")
	assert.Equal(t, true, spec["internet"])
	assert.Len(t, spec["connections"], 1)
}

func TestCreate_APolicyOfAnEarlierSandboxOfTheNameGivesTheNewOneNothing(t *testing.T) {
	p, f := newTestProvider(t)
	left := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "sandbox.garam.sh/v1alpha1", "kind": "EgressPolicy",
		"spec": map[string]any{"hosts": []any{"old.example"}, "internet": true},
	}}
	left.SetName("ws")
	left.SetNamespace(testNamespace)
	left.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "agents.x-k8s.io/v1beta1", Kind: "Sandbox", Name: "ws", UID: "gone"}})
	require.NoError(t, f.dynamic.Tracker().Create(egressPolicies, left, testNamespace))

	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)

	assert.Equal(t, map[string]any{"routes": []any{"anthropic"}, "hosts": []any{toolHost}}, specOfPolicy(t, f, "ws"))
	owners := policyOf(t, f, "ws").GetOwnerReferences()
	require.Len(t, owners, 1)
	assert.Equal(t, f.sandbox(t, "ws").GetUID(), owners[0].UID, "so the collection of the old Sandbox keeps the policy")
}

func TestSetEgress_IsAppliedAgainToWhatAnotherWriterWroteMeanwhile(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)
	conflicts := 1
	f.dynamic.PrependReactor("update", "egresspolicies", func(k8stesting.Action) (bool, runtime.Object, error) {
		if conflicts == 0 {
			return false, nil, nil
		}
		conflicts--
		return true, nil, apierrors.NewConflict(egressPolicies.GroupResource(), "ws", nil)
	})

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Hosts: []string{namedHost}}))

	assert.Equal(t, []string{toolHost, namedHost}, hostsOf(t, policyOf(t, f, "ws")))
}

func TestSetEgress_AClusterWithoutTheDefinitionIsToldApartAndNothingToSayIsNoFailure(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	f.dynamic.PrependReactor("*", "egresspolicies", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(egressPolicies.GroupResource(), "ws")
	})

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{}))
	assert.ErrorIs(t, p.SetEgress(t.Context(), "ws", Egress{Hosts: []string{namedHost}}), ErrNoEgressPolicies)
}

func TestSetEgress_AWorkspaceThatIsNotThereIsNotFound(t *testing.T) {
	p, _ := newTestProvider(t)

	assert.ErrorIs(t, p.SetEgress(context.Background(), "ws", Egress{}), v1alpha1.ErrNotFound)
}

// openPolicy is a workspace whose policy opens the internet beside a named host.
func openPolicy(t *testing.T) (*Provider, *fakeCluster) {
	t.Helper()
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", proxied())
	require.NoError(t, err)
	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Hosts: []string{namedHost}, Internet: InternetOn}))

	return p, f
}

func TestCloseInternet_TakesTheInternetOffAndNothingElseWithoutReadingTheSandbox(t *testing.T) {
	p, f := openPolicy(t)
	f.dynamic.PrependReactor("*", "sandboxes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, assert.AnError
	})

	require.NoError(t, p.CloseInternet(t.Context(), "ws"))

	assert.Equal(t, map[string]any{"routes": []any{"anthropic"}, "hosts": []any{toolHost, namedHost}}, specOfPolicy(t, f, "ws"))
	f.dynamic.ClearActions()
	require.NoError(t, p.CloseInternet(t.Context(), "ws"))
	require.NoError(t, p.CloseInternet(t.Context(), "none"), "a workspace without a policy is open to nothing")
	for _, action := range f.dynamic.Actions() {
		assert.Equal(t, "get", action.GetVerb(), "a closed policy is not written again")
	}
}

func TestCloseInternet_ClosesWhatAnotherWriterWroteMeanwhile(t *testing.T) {
	p, f := openPolicy(t)
	conflicts := 1
	f.dynamic.PrependReactor("update", "egresspolicies", func(k8stesting.Action) (bool, runtime.Object, error) {
		if conflicts == 0 {
			return false, nil, nil
		}
		conflicts--
		return true, nil, apierrors.NewConflict(egressPolicies.GroupResource(), "ws", nil)
	})

	require.NoError(t, p.CloseInternet(t.Context(), "ws"))

	assert.NotContains(t, specOfPolicy(t, f, "ws"), "internet")
}

func TestSetEgress_APolicyThatNamesNothingIsDeletedAtTheVersionItWasReadAt(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Internet: InternetOn}))
	held := policyOf(t, f, "ws").DeepCopy()
	held.SetResourceVersion("41")
	require.NoError(t, f.dynamic.Tracker().Update(egressPolicies, held, testNamespace))
	f.dynamic.ClearActions()

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{}))

	var deleted []k8stesting.DeleteActionImpl
	for _, action := range f.dynamic.Actions() {
		if d, ok := action.(k8stesting.DeleteActionImpl); ok {
			deleted = append(deleted, d)
		}
	}
	require.Len(t, deleted, 1)
	require.NotNil(t, deleted[0].DeleteOptions.Preconditions)
	require.NotNil(t, deleted[0].DeleteOptions.Preconditions.ResourceVersion)
	assert.Equal(t, "41", *deleted[0].DeleteOptions.Preconditions.ResourceVersion)
}

func TestSetEgress_ARouteOfAConnectionsNameIsLeftOutWhileTheConnectionIsThere(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", boundTo("anthropic", codehub.Name))
	require.NoError(t, err)

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{Connections: []Connection{codehub}}))

	assert.Equal(t, []string{"anthropic"}, routesOf(t, policyOf(t, f, "ws")))

	require.NoError(t, p.SetEgress(t.Context(), "ws", Egress{}))
	assert.Equal(t, []string{"anthropic", codehub.Name}, routesOf(t, policyOf(t, f, "ws")),
		"the route is named again once no connection has its name")
}

func TestNamesHost_TakesWhatThePolicysDefinitionTakes(t *testing.T) {
	label := strings.Repeat("a", 63)
	for host, want := range map[string]bool{
		namedHost: true, "*.example.org": true, "example.org:8443": true, label + ".example": true,
		label + "a.example": false, "Example.org": false, "example.org:0": false, "example.org/a": false, "": false,
		strings.Repeat(label+".", 4) + "example.org": false,
	} {
		assert.Equal(t, want, NamesHost(host), host)
	}
}

func TestList_LeavesOutASandboxWhoseRecordCannotBeReadAndSaysSo(t *testing.T) {
	p, f := newTestProvider(t)
	log := &bytes.Buffer{}
	p.cfg.Log = slog.New(slog.NewTextHandler(log, nil))
	for _, name := range []v1alpha1.Name{"broken", "ws"} {
		_, _, err := p.Create(t.Context(), name, testSpec())
		require.NoError(t, err)
	}
	broken := f.sandbox(t, "broken").DeepCopy()
	annotations := broken.GetAnnotations()
	annotations[annotationSpec] = "{"
	broken.SetAnnotations(annotations)
	require.NoError(t, f.dynamic.Tracker().Update(sandboxes, broken, testNamespace))

	all, err := p.List(t.Context())

	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, v1alpha1.Name("ws"), all[0].Name)
	assert.Contains(t, log.String(), "sandbox=broken")

	labels, err := p.Labels(t.Context())
	require.NoError(t, err)
	assert.Len(t, labels, 2, "its labels are read without its record")
	assert.Equal(t, f.sandbox(t, "broken").GetLabels(), labels["broken"])
}
