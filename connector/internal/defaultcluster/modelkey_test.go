package defaultcluster_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/defaultcluster/clustertest"
	"github.com/garamsh/garam/lib/grn"
)

func keyed(t *testing.T, namespace, harness string, annotations map[string]any) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{
		"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot",
		"metadata": map[string]any{"namespace": namespace, "name": "bot", "annotations": annotations},
		"spec": map[string]any{"persona": map[string]any{"role": "r"},
			"agent": map[string]any{"harness": harness, "auth": "apiKey", "accounts": []string{"claude"}}}})
	require.NoError(t, err)
	return encoded
}

func annotationsOf(kube *clustertest.Memory, namespace string) map[string]any {
	meta, _ := kube.Object(namespace, "Bot", "bot")["metadata"].(map[string]any)
	annotations, _ := meta["annotations"].(map[string]any)
	return annotations
}

// A Bot that reaches its model by a key is bound to its own
// organization's key, whatever binding its declaration wrote, so a
// key named alike in another organization reaches no machine of this
// one's; its engine is given the gateway's base URL and the
// placeholder token, never the key.
func TestContained_ABotIsBoundToItsOwnOrganizationsModelKeyAlone(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	theirs, err := grn.ModelKeyBinding(b.Org, "claude")
	require.NoError(t, err)

	outcome := apply(t, applier, a, "id-a", keyed(t, "org-a", "claude-code",
		map[string]any{defaultcluster.AnnotationLLMBinding: theirs, "llm.garam.sh/other": "x", "kept": "y"}))
	require.Equal(t, declaration.Applied, outcome.Result, outcome.Message)

	ours, err := grn.ModelKeyBinding(a.Org, "claude")
	require.NoError(t, err)
	annotations := annotationsOf(kube, "org-a")
	assert.Equal(t, ours, annotations[defaultcluster.AnnotationLLMBinding])
	assert.NotContains(t, annotations, "llm.garam.sh/other")
	assert.Equal(t, "y", annotations["kept"])
	assert.Equal(t, "api.anthropic.com:443", annotations[defaultcluster.AnnotationLLMHost],
		"the machine's gateway carries the model API's host for the key")
	var env map[string]string
	require.NoError(t, json.Unmarshal([]byte(annotations[defaultcluster.AnnotationLLMEnv].(string)), &env))
	assert.Equal(t, map[string]string{
		"ANTHROPIC_BASE_URL": "http://$(MACHINE_GATEWAY):8090/llm/" + ours + "/",
		"ANTHROPIC_API_KEY":  "$(MACHINE_LLM_TOKEN)",
	}, env)
}

// A Bot that names no key, or reaches its model by a login, carries no
// binding, and a harness that takes no key through the gateway is
// refused rather than run without its model.
func TestContained_OnlyABotThatUsesAKeyIsBound(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	require.Equal(t, declaration.Applied, apply(t, applier, a, "id-a",
		object(t, "Bot", "org-a", "bot", nil)).Result)
	assert.NotContains(t, annotationsOf(kube, "org-a"), defaultcluster.AnnotationLLMBinding)
	assert.NotContains(t, annotationsOf(kube, "org-a"), defaultcluster.AnnotationLLMHost)

	refused := apply(t, applier, b, "id-b", keyed(t, "org-b", "acp", nil))
	assert.Equal(t, declaration.Refused, refused.Result)
	assert.Contains(t, refused.Message, `"acp"`)
	assert.Zero(t, kube.Count("org-b", "Bot"))
}
