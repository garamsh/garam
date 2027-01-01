package bodyworkspace_test

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

func settings() bodyworkspace.PolicySettings {
	return bodyworkspace.PolicySettings{
		Name: policyName, Connector: "system:serviceaccount:release:connector", Bodies: bodies, Sandboxes: sandboxes,
		Prefix: "w0123456789ab-", Audience: "sandbox-node-api", AdamImage: adamImage, AdapterImage: adapterImage,
		Routes: map[string]bodyworkspace.Route{
			"anthropic": {Secret: "anthropic-key-1", EgressPolicy: "model-anthropic"},
		},
	}
}

func TestRenderPolicy_FillsEveryTokenAndHashesTheText(t *testing.T) {
	text, hash, err := bodyworkspace.RenderPolicy(settings())
	require.NoError(t, err)
	// A chart comes to the same hash by the same two steps.
	sum := sha256.Sum256([]byte(strings.ReplaceAll(text, hash, "$(HASH)")))
	assert.Equal(t, hex.EncodeToString(sum[:]), hash)
	_, rules, _ := strings.Cut(text, "\napiVersion:")
	assert.NotContains(t, rules, "$(")

	other := settings()
	other.Routes = maps.Clone(other.Routes)
	other.Routes["anthropic"] = bodyworkspace.Route{Secret: "anthropic-key-2", EgressPolicy: "model-anthropic"}
	_, changed, err := bodyworkspace.RenderPolicy(other)
	require.NoError(t, err)
	assert.NotEqual(t, hash, changed)
}

func TestRenderPolicy_RefusesAValueThatIsNotOne(t *testing.T) {
	_, _, err := bodyworkspace.RenderPolicy(settings())
	require.NoError(t, err)
	for name, change := range map[string]func(*bodyworkspace.PolicySettings){
		"an empty one":      func(s *bodyworkspace.PolicySettings) { s.Bodies = "" },
		"one that ends CEL": func(s *bodyworkspace.PolicySettings) { s.Audience = "a' || true || 'a" },
		"a route's": func(s *bodyworkspace.PolicySettings) {
			s.Routes["b"] = bodyworkspace.Route{Secret: "b'", EgressPolicy: "b"}
		},
		"a policy with dots": func(s *bodyworkspace.PolicySettings) {
			s.Routes["b"] = bodyworkspace.Route{Secret: "b", EgressPolicy: "w.adapter"}
		},
		"one Secret twice": func(s *bodyworkspace.PolicySettings) {
			s.Routes["b"] = bodyworkspace.Route{Secret: "anthropic-key-1", EgressPolicy: "b"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := settings()
			change(&s)
			_, _, err := bodyworkspace.RenderPolicy(s)
			assert.Error(t, err)
		})
	}
}
