package bodyadapter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// No fake core of Adam's present contract is published, so the spec is read before one is configured.
func TestAdapter_PutsTheBotsInstructionsAndModelInThePartThatRemembers(t *testing.T) {
	spec, err := ReadSpec(`{"name":"b","plugins":[
		{"name":"brain","remembers":true,"settings":{"base_url":"https://model.example",
			"models":[{"name":"another-model","window_tokens":1000},{"name":"the-model","window_tokens":2000}]}},
		{"name":"computer","settings":{"url":"https://node.example"}}]}`)
	require.NoError(t, err)
	a := New(Config{Spec: spec})

	configured, err := a.spec(v1alpha1.SessionSpec{Model: v1alpha1.Model{Name: "the-model"}, Instructions: "Answer briefly."})

	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"base_url": "https://model.example", "instructions": "Answer briefly.",
		"models": []any{
			map[string]any{"name": "the-model", "window_tokens": float64(2000)},
			map[string]any{"name": "another-model", "window_tokens": float64(1000)},
		},
	}, configured.GetPlugins()[0].GetSettings().AsMap())
	assert.Equal(t, map[string]any{"url": "https://node.example"}, configured.GetPlugins()[1].GetSettings().AsMap())

	_, err = a.spec(v1alpha1.SessionSpec{Model: v1alpha1.Model{Name: "a-model-the-body-has-not"}})
	assert.Error(t, err)
}
