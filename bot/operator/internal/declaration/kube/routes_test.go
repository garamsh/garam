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
	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
)

const (
	clusterRoleKind = "ClusterRole"
	readyType       = "Ready"
	anthropic       = "anthropic"
	openai          = "openai"
)

// modelProvider writes a ModelProvider named name with spec, and with status where it is not nil, as the
// cluster's administrator and its sandbox implementation do, and removes it when the test ends.
func modelProvider(t *testing.T, name string, spec, status map[string]any) {
	t.Helper()
	ctx := context.Background()
	provider := &unstructured.Unstructured{Object: map[string]any{specKey: spec}}
	provider.SetAPIVersion(sandboxGroup + "/v1alpha1")
	provider.SetKind("ModelProvider")
	provider.SetName(name)
	require.NoError(t, k8sClient.Create(ctx, provider))
	t.Cleanup(func() { _ = k8sClient.Delete(context.Background(), provider) })
	if status != nil {
		provider.Object[statusKey] = status
		require.NoError(t, k8sClient.Status().Update(ctx, provider))
	}
}

// modelAPI is a ModelProvider's spec: the model API of kind at host, allowing model, its key in Secret.
func modelAPI(kind, host, model, secret string) map[string]any {
	return map[string]any{"provider": kind, "host": host, "allowedModels": []any{model},
		secretRefKey: map[string]any{nameField: secret, keyField: apiKeyKey}}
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

// The connector lists the cluster's model providers under the chart's ClusterRole (operator ADR 0120) and
// reports each by name, its one host, its model API and its Ready condition, never where its key is kept;
// without the role they are unreadable rather than none (cluster-connection REP-15), as with get alone.
func TestRoutes_ReadsEachModelProviderByNameAndNeverWhereItsKeyIsKept(t *testing.T) {
	ctx := context.Background()
	modelProvider(t, openai, modelAPI(openai, "api.openai.com", "gpt-5", "openai-admin-key"),
		map[string]any{"conditions": []any{map[string]any{"type": readyType, "status": "False", "reason": "KeyMissing",
			"message": "the Secret openai-admin-key holds no key api-key", "lastTransitionTime": "2026-12-18T00:00:00Z"}}})
	modelProvider(t, anthropic, modelAPI(anthropic, "api.anthropic.com", "claude-sonnet", "anthropic-admin-key"), nil)
	relayed := modelAPI(anthropic, "models.example.com:8443", "claude-sonnet", "relay-key")
	relayed["basePath"], relayed["keyHeader"], relayed["remoteTools"] = "/api", "authorization", "deny"
	modelProvider(t, "relayed", relayed, map[string]any{"conditions": []any{map[string]any{"type": readyType,
		"status": "True", "reason": "Accepted", "message": "", "lastTransitionTime": "2026-12-18T00:00:00Z"}}})
	rules := func(verbs ...string) []rbacv1.PolicyRule {
		return []rbacv1.PolicyRule{{APIGroups: []string{sandboxGroup}, Resources: []string{modelProviders}, Verbs: verbs}}
	}
	reader := objectsAs(t, "providers-read", rules(verbGet, verbList, verbWatch))
	getter := objectsAs(t, "providers-get", rules(verbGet))

	var listed []connection.Route
	require.Eventually(t, func() bool {
		var err error
		listed, err = reader.Routes(ctx)
		return err == nil && len(listed) == 3
	}, eventually, tick, "the binding reaches the authorizer, and the three providers are listed")

	assert.Equal(t, []connection.Route{
		{Name: anthropic, Hosts: []string{"api.anthropic.com"},
			LLM:   &connection.RouteLLM{Provider: anthropic, AllowedModels: []string{"claude-sonnet"}},
			Ready: connection.RouteReady{Status: connection.RouteReadyUnknown}},
		{Name: openai, Hosts: []string{"api.openai.com"},
			LLM: &connection.RouteLLM{Provider: openai, AllowedModels: []string{"gpt-5"}},
			Ready: connection.RouteReady{Status: connection.RouteReadyFalse, Reason: "KeyMissing",
				Message: "the Secret openai-admin-key holds no key api-key"}},
		{Name: "relayed", Hosts: []string{"models.example.com:8443"},
			LLM:   &connection.RouteLLM{Provider: anthropic, AllowedModels: []string{"claude-sonnet"}},
			Ready: connection.RouteReady{Status: connection.RouteReadyTrue, Reason: "Accepted"}},
	}, listed, "by name, with no condition read as Unknown")
	encoded, err := json.Marshal(listed)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "anthropic-admin-key", "no route names where its key is kept")

	_, err = getter.Routes(ctx)
	assert.ErrorIs(t, err, modelprovider.ErrUnreadable, "without list, the model providers are not known")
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
