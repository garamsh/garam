package workspaceaccess

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
)

// gatewayProxy is the place's gateway proxy in the tests below.
const gatewayProxy = "http://10.77.255.1:3128"

// A workspace of a place with a gateway proxy reaches the gateway hosts through it, and its own host
// directly: the loopback names are the whole of NO_PROXY, in both spellings.
func TestSpecOf_GivesTheGatewayProxyAndLoopbackAsNoProxy(t *testing.T) {
	place := Place{GatewayProxyURL: gatewayProxy, GatewayHosts: []string{"garam-tool-proxy.bot-tool-proxy.svc:443"}}

	spec := specOf("image", "claude-code", v1alpha1.Resources{}, place, v1alpha1.Capabilities{GatewayHosts: true})

	assert.Equal(t, map[string]string{
		"HTTPS_PROXY": gatewayProxy, "https_proxy": gatewayProxy,
		"NO_PROXY": "127.0.0.1,localhost,::1", "no_proxy": "127.0.0.1,localhost,::1",
	}, spec.Env)
}

func TestSpecOf_GivesNoEnvWhereThePlaceHasNoGatewayProxy(t *testing.T) {
	spec := specOf("image", "claude-code", v1alpha1.Resources{}, Place{}, v1alpha1.Capabilities{GatewayHosts: true})

	assert.Empty(t, spec.Env)
}

// A place's harness context reaches its Claude Code workspaces beside the gateway proxy, and alone
// where it has none. No other harness reads it, so no other workspace is given it.
func TestSpecOf_GivesTheHarnessContextOfThePlaceToClaudeCodeAlone(t *testing.T) {
	place := Place{HarnessContext: harnesscontext.Search, GatewayProxyURL: gatewayProxy}
	served := v1alpha1.Capabilities{GatewayHosts: true}

	with := specOf("image", "claude-code", v1alpha1.Resources{}, place, served)
	without := specOf("image", "claude-code", v1alpha1.Resources{}, Place{HarnessContext: harnesscontext.Upfront}, v1alpha1.Capabilities{})

	assert.Equal(t, harnesscontext.Search, with.Env[harnesscontext.Variable])
	assert.Equal(t, gatewayProxy, with.Env["HTTPS_PROXY"])
	assert.Equal(t, map[string]string{harnesscontext.Variable: harnesscontext.Upfront}, without.Env)
	for _, harness := range []string{"codex", "opencode"} {
		other := specOf("image", harness, v1alpha1.Resources{}, place, served)
		assert.NotContains(t, other.Env, harnesscontext.Variable, harness)
		assert.Equal(t, gatewayProxy, other.Env["HTTPS_PROXY"], harness)
	}
}

// A workspace's name finds the files its Bot already has, so what the name is made of never changes: this
// pair is written down, not computed.
func TestWorkspaceName_IsTheNameThePlacesWorkspacesAlreadyHave(t *testing.T) {
	name := workspaceName(Release{Namespace: "garam-system", Name: "garam"}, Bot{Namespace: "game-team", Name: miraName},
		"0b9a7c1e-5d3f-4e52-9a41-6f2f1d0c8b7a", "main")

	assert.Equal(t, v1alpha1.Name("wda9171b0fc63-1e57ab78f15e8bedf32de40827030b7811e7fbba"), name)
}
