package daemon

import (
	"fmt"
	"slices"

	"github.com/garamsh/garam/bot/api/egresssocket"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// modelKeyLife is how long a Bot's client keeps the placeholder of its model key before it asks
// again (TOK-1): the owner may take the key back or give another meanwhile.
const modelKeyLife = 10 * 60

// harnessModels is the model API each harness reaches its model at with an API key: the provider of
// the model keys the PC's egress gateway puts in that it takes. A harness not named here runs on the
// owner's login alone.
var harnessModels = map[string]string{
	"claude-code": "anthropic",
	"codex":       "openai",
}

// gatewayModel answers the model key the PC's egress gateway puts in for the Bot of c in t's
// workspace, and false where there is none: the provider reaches no gateway, the Bot declares that
// it runs on a login, its harness takes no API key, or the desktop gave the Bot no key of its
// harness's model API (bot ADR 0096). Of several, the first the desktop listed is the Bot's.
func gatewayModel(c caller, t target) (egresssocket.Model, bool, error) {
	if t.provider == nil || t.provider.EgressGateway == "" || c.bot.Subscription {
		return egresssocket.Model{}, false, nil
	}
	provider, ok := harnessModels[c.bot.Harness]
	if !ok {
		return egresssocket.Model{}, false, nil
	}
	models, err := egresssocket.ReadModels(t.provider.EgressGateway, c.name)
	if err != nil {
		return egresssocket.Model{}, false, fmt.Errorf("the egress gateway's model keys: %w", err)
	}
	i := slices.IndexFunc(models, func(m egresssocket.Model) bool {
		return m.Provider == provider && m.Secret != "" && m.Placeholder != ""
	})
	if i < 0 {
		return egresssocket.Model{}, false, nil
	}

	return models[i], true, nil
}

// modelOf is the model WS-1 names for the Bot of c: the gateway's LLM listener for its model key, and
// none where it has none, as it then reaches its model by the owner's login.
func modelOf(c caller, t target) (access.Model, error) {
	m, ok, err := gatewayModel(c, t)
	if err != nil || !ok {
		return access.Model{}, err
	}

	return access.Model{BaseURL: egresssocket.LLMURL(m.Secret)}, nil
}
