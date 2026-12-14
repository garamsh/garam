package defaultcluster

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// The annotations the connector writes on a Bot that reaches its model
// by its organization's model key (ADR-0307). The manager that makes
// the Bot's machine binds the machine to the binding's sealed secret
// under a per-machine placeholder, has its gateway carry the model
// API's host the host annotation names (mvmd ADR 0111 item 3), and
// gives the engine the variables of the env annotation with that
// placeholder put in; the runtime inside the machine puts in its
// gateway's address (ADR-0312). Every annotation
// under the prefix is the connector's: one the declaration wrote is
// dropped, so no organization names another's binding.
const (
	llmAnnotationPrefix = "llm.garam.sh/"
	// AnnotationLLMBinding names the sealed secret, grn.ModelKeyBinding.
	AnnotationLLMBinding = llmAnnotationPrefix + "binding"
	// AnnotationLLMEnv is the engine's variables, a JSON object.
	AnnotationLLMEnv = llmAnnotationPrefix + "env"
	// AnnotationLLMHost is the model API's host:port, which the
	// machine's gateway hosts hold for the key to be put in.
	AnnotationLLMHost = llmAnnotationPrefix + "host"
	// GatewayVariable and TokenVariable are what the machine's gateway
	// address and its placeholder token are put in for.
	GatewayVariable = "$(MACHINE_GATEWAY)"
	TokenVariable   = "$(MACHINE_LLM_TOKEN)"
	// llmPort is the LLM gateway's port on the machine's gateway
	// (`garamsh/mvmd#1029`).
	llmPort = 8090
)

// engineVariables are the base URL's and the API key's variables of
// each harness that takes a model key through the gateway, and the
// host:port of the model API it calls, the one host the platform seals
// its key for.
var engineVariables = map[string][3]string{
	"claude-code": {"ANTHROPIC_BASE_URL", "ANTHROPIC_API_KEY", "api.anthropic.com:443"},
	"codex":       {"OPENAI_BASE_URL", "OPENAI_API_KEY", "api.openai.com:443"},
}

// ModelHost is the host:port of the model API harness calls through
// the gateway, false for a harness that takes no key through it.
func ModelHost(harness string) (string, bool) {
	names, ok := engineVariables[harness]
	return names[2], ok
}

// EngineEnv is the engine's variables for a harness bound to binding:
// the LLM gateway's base URL,
// `http://<machine gateway>:8090/llm/<binding>/`, and the per-machine
// placeholder token as its API key, never the key.
func EngineEnv(harness, binding string) (map[string]string, bool) {
	names, ok := engineVariables[harness]
	if !ok {
		return nil, false
	}
	return map[string]string{
		names[0]: fmt.Sprintf("http://%s:%d/llm/%s/", GatewayVariable, llmPort, binding),
		names[1]: TokenVariable,
	}, true
}

// bindModelKey answers the Bot object with the connector's model key
// annotations: dropped where the declaration wrote any, and written
// where the Bot reaches its model by a key (`agent.auth: apiKey`) and
// names an account, the first of which is the organization's model
// key it is bound to. It answers a refusal's reason for a harness that
// takes no key through the gateway. The binding is read off the
// instance's organization alone, never off the declaration.
func bindModelKey(object json.RawMessage, org string) (json.RawMessage, string, error) {
	var read map[string]any
	if err := json.Unmarshal(object, &read); err != nil {
		return nil, "", errorx.Wrap(err, "read the Bot", errorx.KindInvalidArgument)
	}
	metadata, _ := read["metadata"].(map[string]any)
	if metadata == nil {
		metadata = map[string]any{}
		read["metadata"] = metadata
	}
	annotations, _ := metadata["annotations"].(map[string]any)
	for name := range annotations {
		if strings.HasPrefix(name, llmAnnotationPrefix) {
			delete(annotations, name)
		}
	}
	spec, _ := read["spec"].(map[string]any)
	agent, _ := spec["agent"].(map[string]any)
	accounts, _ := agent["accounts"].([]any)
	if agent["auth"] != "apiKey" || len(accounts) == 0 {
		out, err := json.Marshal(read)
		return out, "", err
	}
	account, _ := accounts[0].(string)
	binding, err := grn.ModelKeyBinding(org, account)
	if err != nil {
		return nil, "", err
	}
	harness, _ := agent["harness"].(string)
	env, ok := EngineEnv(harness, binding)
	if !ok {
		return nil, fmt.Sprintf("the harness %q takes no model key through the default cluster's gateway", harness), nil
	}
	encoded, err := json.Marshal(env)
	if err != nil {
		return nil, "", err
	}
	if annotations == nil {
		annotations = map[string]any{}
	}
	annotations[AnnotationLLMBinding] = binding
	annotations[AnnotationLLMEnv] = string(encoded)
	annotations[AnnotationLLMHost], _ = ModelHost(harness)
	metadata["annotations"] = annotations
	out, err := json.Marshal(read)
	return out, "", err
}
