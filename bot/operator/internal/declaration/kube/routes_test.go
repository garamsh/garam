package kube_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	nodev1 "k8s.io/api/node/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/rest"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration/kube"
	"github.com/garamsh/garam/bot/operator/internal/egressroute"
)

const (
	clusterRoleKind = "ClusterRole"
	readyType       = "Ready"
	anthropic       = "anthropic"
	openai          = "openai"
	hostsKey        = "hosts"
)

// egressRoute writes an EgressRoute named name with spec, and with status where it is not nil, as the
// cluster's administrator and its node agents do, and removes it when the test ends.
func egressRoute(t *testing.T, name string, spec, status map[string]any) {
	t.Helper()
	ctx := context.Background()
	route := &unstructured.Unstructured{Object: map[string]any{specKey: spec}}
	route.SetAPIVersion(sandboxGroup + "/v1alpha1")
	route.SetKind("EgressRoute")
	route.SetName(name)
	require.NoError(t, k8sClient.Create(ctx, route))
	t.Cleanup(func() { _ = k8sClient.Delete(context.Background(), route) })
	if status != nil {
		route.Object[statusKey] = status
		require.NoError(t, k8sClient.Status().Update(ctx, route))
	}
}

// llm is an EgressRoute's model API of provider, allowing model.
func llm(provider, model string) map[string]any {
	return map[string]any{"provider": provider, "allowedModels": []any{model}}
}

// objectsAs is Objects impersonating a ServiceAccount of its own, granted rules cluster-wide.
func objectsAs(t *testing.T, name string, rules []rbacv1.PolicyRule) *kube.Objects {
	t.Helper()
	ctx := context.Background()
	ns := namespace(t)
	require.NoError(t, k8sClient.Create(ctx, &rbacv1.ClusterRole{Name: name, Rules: rules}))
	require.NoError(t, k8sClient.Create(ctx, &rbacv1.ClusterRoleBinding{Name: name,
		RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: clusterRoleKind, Name: name},
		Subjects: []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: ns, Name: name}},
	}))
	impersonated := rest.CopyConfig(cfg)
	impersonated.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:" + ns + ":" + name}
	objects, err := kube.New(impersonated, []string{ns})
	require.NoError(t, err)
	return objects
}

// The connector lists the cluster's routes under the chart's ClusterRole (operator ADR 0120) and reports
// each by name, hosts, model API and Ready condition, never where its key is kept; without the role the
// routes are unreadable rather than none (cluster-connection REP-15), as they are with get alone.
func TestRoutes_ReadsEachRouteByNameAndNeverWhereItsKeyIsKept(t *testing.T) {
	ctx := context.Background()
	egressRoute(t, openai, map[string]any{hostsKey: []any{"api.openai.com"},
		llmKey:       llm(openai, "gpt-5"),
		secretRefKey: map[string]any{nameField: "openai-admin-key", keyField: apiKeyKey}},
		map[string]any{"conditions": []any{map[string]any{"type": readyType, "status": "False", "reason": "KeyMissing",
			"message": "the Secret openai-admin-key holds no key api-key", "lastTransitionTime": "2026-12-18T00:00:00Z"}}})
	egressRoute(t, anthropic, map[string]any{hostsKey: []any{"api.anthropic.com"},
		llmKey:       llm(anthropic, "claude-sonnet"),
		secretRefKey: map[string]any{nameField: "anthropic-admin-key", keyField: apiKeyKey}}, nil)
	egressRoute(t, "github", map[string]any{hostsKey: []any{"api.github.com"}, "connection": "github-app"},
		map[string]any{"conditions": []any{map[string]any{"type": readyType, "status": "True", "reason": "Accepted",
			"message": "", "lastTransitionTime": "2026-12-18T00:00:00Z"}}})
	routes := func(verbs ...string) []rbacv1.PolicyRule {
		return []rbacv1.PolicyRule{{APIGroups: []string{sandboxGroup}, Resources: []string{egressRoutes}, Verbs: verbs}}
	}
	reader := objectsAs(t, "routes-read", routes(verbGet, verbList, verbWatch))
	getter := objectsAs(t, "routes-get", routes(verbGet))

	var listed []connection.Route
	require.Eventually(t, func() bool {
		var err error
		listed, err = reader.Routes(ctx)
		return err == nil && len(listed) == 3
	}, eventually, tick, "the binding reaches the authorizer, and the three routes are listed")

	assert.Equal(t, []connection.Route{
		{Name: anthropic, Hosts: []string{"api.anthropic.com"},
			LLM:   &connection.RouteLLM{Provider: anthropic, AllowedModels: []string{"claude-sonnet"}},
			Ready: connection.RouteReady{Status: connection.RouteReadyUnknown}},
		{Name: "github", Hosts: []string{"api.github.com"},
			Ready: connection.RouteReady{Status: connection.RouteReadyTrue, Reason: "Accepted"}},
		{Name: openai, Hosts: []string{"api.openai.com"},
			LLM: &connection.RouteLLM{Provider: openai, AllowedModels: []string{"gpt-5"}},
			Ready: connection.RouteReady{Status: connection.RouteReadyFalse, Reason: "KeyMissing",
				Message: "the Secret openai-admin-key holds no key api-key"}},
	}, listed, "by name, with no condition read as Unknown")
	encoded, err := json.Marshal(listed)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "anthropic-admin-key", "no route names where its key is kept")
	assert.NotContains(t, string(encoded), "github-app", "nor the app connection it takes its token from")

	_, err = getter.Routes(ctx)
	assert.ErrorIs(t, err, egressroute.ErrUnreadable, "without list, the routes are not known")
}

// A route's llm may name where its API is, the header its key goes in and whether its model may run
// tools elsewhere; a report carries none of them and reads the rest of the route as without them.
func TestRoutes_ReadsAnLLMRouteThatNamesABasePathKeyHeaderAndRemoteTools(t *testing.T) {
	spec := llm(anthropic, "claude-sonnet")
	spec["basePath"] = "/api"
	spec["keyHeader"] = "authorization"
	spec["remoteTools"] = "deny"
	egressRoute(t, "relayed", map[string]any{hostsKey: []any{"models.example.com"}, llmKey: spec,
		secretRefKey: map[string]any{nameField: "relay-key", keyField: apiKeyKey}}, nil)
	reader := objectsAs(t, "routes-llm-fields", []rbacv1.PolicyRule{{APIGroups: []string{sandboxGroup},
		Resources: []string{egressRoutes}, Verbs: []string{verbGet, verbList, verbWatch}}})

	var listed []connection.Route
	require.Eventually(t, func() bool {
		var err error
		listed, err = reader.Routes(context.Background())
		return err == nil && len(listed) == 1
	}, eventually, tick, "the binding reaches the authorizer, and the route is listed")

	assert.Equal(t, []connection.Route{{Name: "relayed", Hosts: []string{"models.example.com"},
		LLM:   &connection.RouteLLM{Provider: anthropic, AllowedModels: []string{"claude-sonnet"}},
		Ready: connection.RouteReady{Status: connection.RouteReadyUnknown}}}, listed)
}

// The connector reads the capabilities its RuntimeClass announces in the annotation
// sandbox.garam.sh/capabilities and reports the valid entries as announced (cluster-connection REP-16);
// it holds the right on that class alone, so another class is unreadable.
func TestCapabilities_ReadsTheValidEntriesTheRuntimeClassAnnouncesWhereItsRightNamesTheClass(t *testing.T) {
	ctx := context.Background()
	for name, announced := range map[string]string{
		"capabilities-announced": "node-api/v1, Bad/v1, grow-disk/v1,grow-disk/v2,node-api/v1,future-thing/v9,no-version",
		"capabilities-none":      "",
	} {
		class := &nodev1.RuntimeClass{Handler: "runc"}
		class.SetName(name)
		class.SetAnnotations(map[string]string{connection.AnnotationCapabilities: announced})
		require.NoError(t, k8sClient.Create(ctx, class))
		t.Cleanup(func() { _ = k8sClient.Delete(context.Background(), class) })
	}
	reader := objectsAs(t, "capabilities-read", []rbacv1.PolicyRule{{APIGroups: []string{"node.k8s.io"},
		Resources: []string{"runtimeclasses"}, ResourceNames: []string{"capabilities-announced", "capabilities-none"},
		Verbs: []string{verbGet}}})

	var got []string
	require.Eventually(t, func() bool {
		var err error
		got, err = reader.Capabilities(ctx, "capabilities-announced")
		return err == nil
	}, eventually, tick, "the binding reaches the authorizer")
	assert.Equal(t, []string{"node-api/v1", "grow-disk/v1", "grow-disk/v2", "future-thing/v9"}, got,
		"the valid entries once, as announced, a name garam does not know among them")

	none, err := reader.Capabilities(ctx, "capabilities-none")
	require.NoError(t, err)
	assert.Equal(t, []string{}, none, "a class announcing none answers none, not an error")

	_, err = reader.Capabilities(ctx, "another-class")
	assert.Error(t, err, "a class the right does not name cannot be read")
}
