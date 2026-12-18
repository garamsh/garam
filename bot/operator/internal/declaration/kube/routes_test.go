package kube_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
	route.SetAPIVersion(mvmdGroup + "/v1alpha1")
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
	require.NoError(t, k8sClient.Create(ctx, &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: name}, Rules: rules}))
	require.NoError(t, k8sClient.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: name},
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
		"llm":       llm(openai, "gpt-5"),
		"secretRef": map[string]any{"name": "openai-admin-key", "key": "api-key"}},
		map[string]any{"conditions": []any{map[string]any{"type": readyType, "status": "False", "reason": "KeyMissing",
			"message": "the Secret openai-admin-key holds no key api-key", "lastTransitionTime": "2026-12-18T00:00:00Z"}}})
	egressRoute(t, anthropic, map[string]any{hostsKey: []any{"api.anthropic.com"},
		"llm":       llm(anthropic, "claude-sonnet"),
		"secretRef": map[string]any{"name": "anthropic-admin-key", "key": "api-key"}}, nil)
	egressRoute(t, "github", map[string]any{hostsKey: []any{"api.github.com"}, "connection": "github-app"},
		map[string]any{"conditions": []any{map[string]any{"type": readyType, "status": "True", "reason": "Accepted",
			"message": "", "lastTransitionTime": "2026-12-18T00:00:00Z"}}})
	routes := func(verbs ...string) []rbacv1.PolicyRule {
		return []rbacv1.PolicyRule{{APIGroups: []string{mvmdGroup}, Resources: []string{"egressroutes"}, Verbs: verbs}}
	}
	reader := objectsAs(t, "routes-read", routes("get", "list", "watch"))
	getter := objectsAs(t, "routes-get", routes("get"))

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
