package daemon

import (
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// keyWait is why a Bot waits for its model key: a reason of MSG-12.
type keyWait string

// Error implements error.
func (k keyWait) Error() string {
	switch k {
	case v1alpha1.ReasonModelKeyMissing:
		return "the value of the model key the bot was given is not in the owner's keyring"
	case v1alpha1.ReasonModelKeyRefused:
		return "the model key the bot was given names no model, or the bot may not use it now"
	default:
		return "the desktop has not listed the bots' model keys yet"
	}
}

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

// opencodeKeyless are the providers of opencode's that have models that need no login and no key: its own,
// and those that run on the computer.
var opencodeKeyless = []string{opencodeOwn, "ollama", "lmstudio"}

// opencodeOwn is the provider opencode's makers run.
const opencodeOwn = "opencode"

// needsLogin reports whether a Bot of the harness and model reaches its model with a login or a model key
// alone, as one that declares a login does. opencode also has models that need neither, of opencodeKeyless. A
// Bot of it that names no model needs one too: which it would run on is opencode's to choose.
func needsLogin(harness, model string, subscription bool) bool {
	provider, _, named := strings.Cut(model, "/")

	return harness != "opencode" || subscription || !named || !slices.Contains(opencodeKeyless, provider)
}

// enginesOwnModel reports whether the model is one the harness's engine reaches at its own hosts with no
// login.
func enginesOwnModel(harness, model string) bool {
	provider, _, named := strings.Cut(model, "/")

	return harness == "opencode" && named && provider == opencodeOwn
}

// gatewayModel answers the model key the PC's egress gateway puts in for the Bot of c in t's
// workspace, and false where there is none: the provider reaches no gateway, the Bot declares that
// it runs on a login, its harness takes no API key, or the desktop gave the Bot no key of its
// harness's model API (bot ADR 0096). Of several, the first the desktop listed is the Bot's.
func gatewayModel(c caller, t target) (egresssocket.Model, bool, error) {
	if t.provider == nil || t.provider.EgressGateway == "" || c.bot.Subscription {
		return egresssocket.Model{}, false, nil
	}

	if t.provider.Logins == nil && !t.provider.Loginless {
		return listedModelKey(t.provider.EgressGateway, c.name, c.bot.Harness, c.bot.Model)
	}

	return modelKeyOf(t.provider.EgressGateway, c.name, c.bot.Harness, c.bot.Model)
}

// modelKeyOf is listedModelKey, which answers that there is none only where it is known that the Bot
// name was given none: it does not run on the owner's login in place of a key they gave it. It is a
// keyWait where the desktop lists the Bot's key as one it has no use of, or has not listed every
// Bot's yet.
func modelKeyOf(dir, name, harness, model string) (egresssocket.Model, bool, error) {
	provider, ok := gatewayProvider(harness, model)
	if !ok {
		return egresssocket.Model{}, false, nil
	}
	// The mark is read before the list: a key given between the two takes the mark back, lists the key
	// and marks again, and a list read first would then be the old one under the new mark.
	listed, err := egresssocket.ModelsListed(dir)
	if err != nil {
		return egresssocket.Model{}, false, fmt.Errorf("the egress gateway's model keys: %w", err)
	}
	models, err := egresssocket.ReadModels(dir, name)
	if err != nil {
		return egresssocket.Model{}, false, fmt.Errorf("the egress gateway's model keys: %w", err)
	}
	if m, ok := usableModel(models, provider); ok {
		return m, true, nil
	}
	for _, m := range models {
		switch {
		case m.Provider != provider || m.Missing == "":
		case m.Missing == egresssocket.MissingValue:
			return egresssocket.Model{}, false, keyWait(v1alpha1.ReasonModelKeyMissing)
		default:
			return egresssocket.Model{}, false, keyWait(v1alpha1.ReasonModelKeyRefused)
		}
	}
	if !listed {
		return egresssocket.Model{}, false, keyWait(v1alpha1.ReasonModelKeysUnlisted)
	}

	return egresssocket.Model{}, false, nil
}

// listedModelKey answers the first model key of the harness's model API that the gateway of dir puts in for
// the Bot name, and false where there is none.
func listedModelKey(dir, name, harness, model string) (egresssocket.Model, bool, error) {
	provider, ok := gatewayProvider(harness, model)
	if !ok {
		return egresssocket.Model{}, false, nil
	}
	models, err := egresssocket.ReadModels(dir, name)
	if err != nil {
		return egresssocket.Model{}, false, fmt.Errorf("the egress gateway's model keys: %w", err)
	}
	m, ok := usableModel(models, provider)

	return m, ok, nil
}

// usableModel is the first of models that the gateway puts in for the provider's model API.
func usableModel(models []egresssocket.Model, provider string) (egresssocket.Model, bool) {
	i := slices.IndexFunc(models, func(m egresssocket.Model) bool {
		return m.Provider == provider && m.Missing == "" && m.Secret != "" && m.Placeholder != ""
	})
	if i < 0 {
		return egresssocket.Model{}, false
	}

	return models[i], true
}

// modelOf is the model WS-1 names for the Bot of c: the gateway's LLM listener for its model key, and
// none where it has none, as it then reaches its model by the owner's login.
func modelOf(c caller, t target) (access.Model, error) {
	m, ok, err := gatewayModel(c, t)
	if err != nil || !ok {
		return access.Model{}, err
	}

	if m.Cloud != nil {
		return access.Model{BaseURL: m.Cloud.BaseURL, Runs: m.Runs, Cloud: &access.Cloud{API: m.Cloud.API, Region: m.Cloud.Region, Project: m.Cloud.Project}}, nil
	}

	return access.Model{BaseURL: egresssocket.LLMURL(m.Secret), Runs: m.Runs}, nil
}
