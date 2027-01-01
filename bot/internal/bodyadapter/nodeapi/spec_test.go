package nodeapi_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/bodyadapter"
	"github.com/garamsh/garam/bot/internal/bodyadapter/nodeapi"
)

// placed is a spec as pkg/bodyworkspace writes one into ADAM_SPEC: the brain without the bot's
// instructions, and the computer with the placeholder of the node API's token.
const placed = `{
  "name": "bot-1",
  "plugins": [
    {"name": "brain", "program": {"path": "/usr/libexec/adam/adam-brain-llm"}, "image": "adam@sha256:00",
     "box": {"hosts": ["api.anthropic.com:443"]},
     "brain": {"key": "model", "settings": {
       "models": [{"provider": "anthropic", "name": "a-model", "windowTokens": 1000, "maxAnswerTokens": 100,
         "price": {"input": "1", "cacheWrite": "2", "cacheRead": "3", "output": "4"}}],
       "limits": {"maxCostMicrousd": "5"}}}},
    {"name": "computer", "program": {"path": "/usr/libexec/adam/adam-mica"}, "image": "adam@sha256:00",
     "box": {"hosts": ["node.example:443"], "privateHosts": ["node.example:443"], "secrets": [
       {"name": "node-api", "hosts": ["node.example:443"], "placeholder": "{sandbox-route:node-api}"}]},
     "settings": {"url": "https://node.example", "namespace": "computers", "sandbox": "bot-1",
       "secret": "node-api", "folder": "/data"},
     "connection": {}}
  ],
  "routes": [
    {"connection": "host", "brain": "brain", "trustedSources": ["person"]},
    {"connection": "computer", "brain": "brain"}
  ]
}`

func TestOf_ReadsTheComputerOfTheSpecThePlaceWrites(t *testing.T) {
	spec, err := bodyadapter.ReadSpec(placed)
	require.NoError(t, err)

	computer, err := nodeapi.Of(spec, "/run/sandbox/gateway/gateway.sock")

	require.NoError(t, err)
	assert.Equal(t, nodeapi.Computer{
		URL: "https://node.example", Namespace: "computers", Sandbox: "bot-1",
		Token: "{sandbox-route:node-api}", Gateway: "/run/sandbox/gateway/gateway.sock",
	}, computer)
}

func TestOf_RefusesASpecThatDoesNotSayWhereTheComputerIs(t *testing.T) {
	for name, tt := range map[string]struct{ old, new, says string }{
		"no computer plugin":   {`"name": "computer"`, `"name": "desk"`, `no plugin "computer"`},
		"no url":               {`"url": "https://node.example", `, "", `no setting "url"`},
		"no namespace":         {`"namespace": "computers", `, "", `no setting "namespace"`},
		"no sandbox":           {`"sandbox": "bot-1",`, "", `no setting "sandbox"`},
		"no secret":            {`"secret": "node-api", `, "", `no setting "secret"`},
		"a secret not held":    {`"secret": "node-api"`, `"secret": "another"`, "no placeholder"},
		"an address not https": {`"url": "https:`, `"url": "http:`, "not an https one"},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(placed, tt.old, tt.new, 1)
			require.NotEqual(t, placed, text)
			spec, err := bodyadapter.ReadSpec(text)
			require.NoError(t, err)

			_, err = nodeapi.Of(spec, "/gateway.sock")

			assert.ErrorContains(t, err, tt.says)
		})
	}
}
