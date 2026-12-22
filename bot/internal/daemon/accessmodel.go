package daemon

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/egresssocket"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// errModelKeysUnlisted is a gateway's folder the desktop has not listed the Bots' model keys in.
var errModelKeysUnlisted = errors.New("the desktop has not listed them yet")

// modelKeyLife is how long a Bot's client keeps the placeholder of its model key before it asks
// again (TOK-1): the owner may take the key back or give another meanwhile.
const modelKeyLife = 10 * 60

// harnessModels is the model API each harness reaches its model at with an API key: the provider of
// the model keys the PC's egress gateway puts in that it takes. A harness not named here reaches its
// model by the owner's login alone, except opencode, whose model names the API it reaches at.
var harnessModels = map[string]string{
	"claude-code": "anthropic",
	"codex":       "openai",
}

// gatewayProvider answers the model API of the model keys the PC's egress gateway takes for a Bot of
// the harness and model, and false where it takes none: the provider the harness names, except opencode, whose model
// names the provider it reaches, provider/model (MODEL-1), taken where the provider is one of the
// two the desktop gives model keys for.
func gatewayProvider(harness, model string) (string, bool) {
	if provider, ok := harnessModels[harness]; ok {
		return provider, true
	}
	if harness != "opencode" {
		return "", false
	}
	provider, _, ok := strings.Cut(model, "/")
	return provider, ok && (provider == "anthropic" || provider == "openai")
}

// gatewayModel answers the model key the PC's egress gateway puts in for the Bot of c in t's
// workspace, and false where there is none: the provider reaches no gateway, the Bot declares that
// it runs on a login, its harness takes no API key, or the desktop gave the Bot no key of its
// harness's model API (bot ADR 0096). Of several, the first the desktop listed is the Bot's.
func gatewayModel(c caller, t target) (egresssocket.Model, bool, error) {
	if t.provider == nil || t.provider.EgressGateway == "" || c.bot.Subscription {
		return egresssocket.Model{}, false, nil
	}

	m, ok, err := modelKeyOf(t.provider.EgressGateway, c.name, c.bot.Harness, c.bot.Model)
	if err != nil || ok || t.provider.Logins == nil {
		return m, ok, err
	}

	return egresssocket.Model{}, false, modelKeysListed(t.provider.EgressGateway, c.bot.Harness, c.bot.Model)
}

// modelKeysListed fails where the harness takes a model key and the desktop has not yet listed every
// Bot's in the gateway's folder dir: that a Bot has none is not known then, and it does not run on the
// owner's login in place of a key they gave it.
func modelKeysListed(dir, harness, model string) error {
	if _, ok := gatewayProvider(harness, model); !ok {
		return nil
	}
	listed, err := egresssocket.ModelsListed(dir)
	if err == nil && !listed {
		err = errModelKeysUnlisted
	}
	if err != nil {
		return fmt.Errorf("the egress gateway's model keys: %w", err)
	}

	return nil
}

// modelKeyOf answers the first model key of the harness's model API that the gateway of dir puts in for
// the Bot name, and false where there is none.
func modelKeyOf(dir, name, harness, model string) (egresssocket.Model, bool, error) {
	provider, ok := gatewayProvider(harness, model)
	if !ok {
		return egresssocket.Model{}, false, nil
	}
	models, err := egresssocket.ReadModels(dir, name)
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
