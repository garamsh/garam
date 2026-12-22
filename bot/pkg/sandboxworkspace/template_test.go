package sandboxworkspace

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// A Sandbox written as JSON and read back holds its numbers under other types than a template just made.
func TestTemplateChanged_ASerializedSandboxOfTheSameSpecIsUnchanged(t *testing.T) {
	p, _ := newTestProvider(t)
	spec := testSpec()
	spec.Env = map[string]string{"A": "b"}
	sandbox, err := p.sandboxFor("ws", spec, modeRunning)
	require.NoError(t, err)
	written, err := json.Marshal(sandbox.Object)
	require.NoError(t, err)
	made, err := p.podTemplate("ws", spec)
	require.NoError(t, err)

	var plain map[string]any
	require.NoError(t, json.Unmarshal(written, &plain), "numbers read as float64")
	var typed unstructured.Unstructured
	require.NoError(t, typed.UnmarshalJSON(written), "numbers read as the API's client reads them")

	for reading, object := range map[string]map[string]any{"encoding/json": plain, "unstructured": typed.Object} {
		current, _, err := unstructured.NestedFieldNoCopy(object, "spec", "podTemplate")
		require.NoError(t, err)
		assert.False(t, templateChanged(current.(map[string]any), made, made), reading)
	}
}

// The spec of interface 3 names no command, so no Create changes one; this holds the comparison to a
// command the provider comes to write.
func TestTemplateChanged_ACommandTheProviderWritesIsCompared(t *testing.T) {
	template := func(command ...any) map[string]any {
		container := map[string]any{"name": containerName}
		if len(command) > 0 {
			container["command"] = command
		}

		return map[string]any{"spec": map[string]any{"containers": []any{container}}}
	}

	assert.True(t, templateChanged(template("a"), template("a"), template("b")), "another command")
	assert.True(t, templateChanged(template("a"), template("a"), template()), "a command no longer written")
	assert.False(t, templateChanged(template("a"), template("a"), template("a")))
	assert.False(t, templateChanged(template("a"), template(), template()), "a command another set")
}
