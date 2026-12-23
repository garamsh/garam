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

	spec := specOf("image", Class{}, place, v1alpha1.Capabilities{GatewayHosts: true})

	assert.Equal(t, map[string]string{
		"HTTPS_PROXY": gatewayProxy, "https_proxy": gatewayProxy,
		"NO_PROXY": "127.0.0.1,localhost,::1", "no_proxy": "127.0.0.1,localhost,::1",
	}, spec.Env)
}

func TestSpecOf_GivesNoEnvWhereThePlaceHasNoGatewayProxy(t *testing.T) {
	spec := specOf("image", Class{}, Place{}, v1alpha1.Capabilities{GatewayHosts: true})

	assert.Empty(t, spec.Env)
}

// A place's harness context reaches its workspaces beside the gateway proxy, and alone where it has
// none.
func TestSpecOf_GivesTheHarnessContextOfThePlace(t *testing.T) {
	place := Place{HarnessContext: harnesscontext.Search, GatewayProxyURL: gatewayProxy}

	with := specOf("image", Class{}, place, v1alpha1.Capabilities{GatewayHosts: true})
	without := specOf("image", Class{}, Place{HarnessContext: harnesscontext.Upfront}, v1alpha1.Capabilities{})

	assert.Equal(t, harnesscontext.Search, with.Env[harnesscontext.Variable])
	assert.Equal(t, gatewayProxy, with.Env["HTTPS_PROXY"])
	assert.Equal(t, map[string]string{harnesscontext.Variable: harnesscontext.Upfront}, without.Env)
}
