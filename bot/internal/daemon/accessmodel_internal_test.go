package daemon

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// gatewayAccess is a PC's server whose provider reaches the egress gateway in a folder of its own,
// where the desktop gave ada the model keys models.
func gatewayAccess(t *testing.T, permissions string, models []egresssocket.Model) (*accessServer, *onePlace, Service) {
	t.Helper()
	s, place, _, svc := socketAccess(t, v1alpha1.PlacePC, permissions)
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	if models != nil {
		require.NoError(t, egresssocket.WriteModels(dir, "ada", models))
	}
	s.providers["container"].EgressGateway = dir
	return s, place, svc
}

// putAdaRuns declares ada on the harness, running the model, through the real service, as the
// desktop's declaration of her does.
func putAdaRuns(t *testing.T, svc Service, harness, model string) {
	t.Helper()
	putRuns(t, svc, "ada", harness, model)
}

func putRuns(t *testing.T, svc Service, name, harness, model string) {
	t.Helper()
	agent := `"harness":"` + harness + `"`
	if model != "" {
		agent += `,"model":"` + model + `"`
	}
	_, _, err := svc.PutObject(v1alpha1.KindBot, name, []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"`+name+`"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{`+agent+`},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
	require.NoError(t, err)
}

// The desktop gave ada an Anthropic key in the gateway: ada's claude-code reaches the gateway's LLM
// listener with the key's placeholder, and the key's value never reaches the place (bot ADR 0096).
func TestAccessServer_NamesTheGatewaysListenerAndThePlaceholderOfTheBotsModelKey(t *testing.T) {
	s, place, _ := gatewayAccess(t, "", []egresssocket.Model{
		{Provider: "openai", Secret: "gopenai", Placeholder: "garam-secret-o"},
		{Provider: "anthropic", Secret: "ganthropic", Placeholder: "garam-secret-a"},
	})
	key := newKey(t)

	ws := acquired(t, s, place, key)
	assert.Equal(t, access.Model{BaseURL: "http://egress/llm/ganthropic/"}, ws.Model)
	code, body := sessionTokens(t, s, place, key)
	require.Equal(t, http.StatusOK, code, "%s", body)
	var tokens access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &tokens))
	assert.Equal(t, access.Token{Token: "garam-secret-a", ExpiresIn: modelKeyLife}, tokens.Model)
}

// A cloud's deployments go by names of the owner's, which the desktop lists with the key and the Bot's
// client is told, for its declaration may name none of them (bot ADR 0137).
func TestAccessServer_NamesTheModelsOfTheKeyWhereTheDesktopDoes(t *testing.T) {
	s, place, _ := gatewayAccess(t, "", []egresssocket.Model{
		{Provider: "anthropic", Secret: "gfoundry", Placeholder: "garam-secret-f", Runs: []string{"our-opus", "our-haiku"}},
	})

	ws := acquired(t, s, place, newKey(t))
	assert.Equal(t, access.Model{BaseURL: "http://egress/llm/gfoundry/", Runs: []string{"our-opus", "our-haiku"}}, ws.Model)
}

func TestAccessServer_NamesTheCloudTheBotsEngineAsksItself(t *testing.T) {
	s, place, _ := gatewayAccess(t, "", []egresssocket.Model{{
		Provider: "anthropic", Secret: "gvertex", Placeholder: "garam-secret-v", Runs: []string{"claude-sonnet-5-6"},
		Cloud: &egresssocket.Cloud{API: "vertex", BaseURL: "https://aiplatform.googleapis.com/v1", Region: "global", Project: "our-project"},
	}})
	key := newKey(t)

	assert.Equal(t, access.Model{
		BaseURL: "https://aiplatform.googleapis.com/v1", Runs: []string{"claude-sonnet-5-6"},
		Cloud: &access.Cloud{API: access.CloudVertex, Region: "global", Project: "our-project"},
	}, acquired(t, s, place, key).Model)
	code, body := sessionTokens(t, s, place, key)
	require.Equal(t, http.StatusOK, code, "%s", body)
	var tokens access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &tokens))
	assert.Equal(t, "garam-secret-v", tokens.Model.Token)
}

func TestAccessServer_NamesNoModelWhereTheBotHasNoKeyOfItsHarnesssModelAPI(t *testing.T) {
	for name, models := range map[string][]egresssocket.Model{
		"no list":         nil,
		"another API's":   {{Provider: "openai", Secret: "gopenai", Placeholder: "garam-secret-o"}},
		"an empty answer": {},
	} {
		t.Run(name, func(t *testing.T) {
			s, place, _ := gatewayAccess(t, "", models)
			key := newKey(t)

			assert.Zero(t, acquired(t, s, place, key).Model)
			code, body := sessionTokens(t, s, place, key)
			require.Equal(t, http.StatusOK, code, "%s", body)
			var tokens access.SessionTokens
			require.NoError(t, json.Unmarshal(body, &tokens))
			assert.Zero(t, tokens.Model)
		})
	}
}

func TestAccessServer_GivesNoModelKeyToABotThatDeclaresASubscription(t *testing.T) {
	s, place, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
	_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","auth":"subscription"},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	require.NoError(t, egresssocket.WriteModels(dir, "ada", []egresssocket.Model{{Provider: "anthropic", Secret: "ganthropic", Placeholder: "garam-secret-a"}}))
	s.providers["container"].EgressGateway = dir

	assert.Zero(t, acquired(t, s, place, newKey(t)).Model)
}

// The desktop gave ada a key of each API in the gateway: ada's opencode names the provider its
// model reaches at, provider/model (MODEL-1), and takes that API's key (bot ADR 0096).
func TestAccessServer_GivesTheOpencodeBotTheKeyOfTheProviderItsModelNames(t *testing.T) {
	for name, tc := range map[string]struct{ model, secret, placeholder string }{
		"anthropic": {"anthropic/claude-sonnet-4-5", "ganthropic", "garam-secret-a"},
		"openai":    {"openai/gpt-5", "gopenai", "garam-secret-o"},
	} {
		t.Run(name, func(t *testing.T) {
			s, place, svc := gatewayAccess(t, "", []egresssocket.Model{
				{Provider: "anthropic", Secret: "ganthropic", Placeholder: "garam-secret-a"},
				{Provider: "openai", Secret: "gopenai", Placeholder: "garam-secret-o"},
			})
			putAdaRuns(t, svc, "opencode", tc.model)
			key := newKey(t)

			ws := acquired(t, s, place, key)
			assert.Equal(t, access.Model{BaseURL: "http://egress/llm/" + tc.secret + "/"}, ws.Model)
			code, body := sessionTokens(t, s, place, key)
			require.Equal(t, http.StatusOK, code, "%s", body)
			var tokens access.SessionTokens
			require.NoError(t, json.Unmarshal(body, &tokens))
			assert.Equal(t, access.Token{Token: tc.placeholder, ExpiresIn: modelKeyLife}, tokens.Model)
		})
	}
}

// The opencode bot runs a model the desktop gives no key for, or one naming no provider at all:
// no key reaches it (bot ADR 0096).
func TestAccessServer_GivesNoModelKeyToAnOpencodeBotOfNoAPITheGatewaySpeaks(t *testing.T) {
	for name, model := range map[string]string{
		"another provider's": "ollama/llama3.3",
		"no provider named":  "claude-sonnet-4-5",
		"no model":           "",
	} {
		t.Run(name, func(t *testing.T) {
			s, place, svc := gatewayAccess(t, "", []egresssocket.Model{
				{Provider: "anthropic", Secret: "ganthropic", Placeholder: "garam-secret-a"},
			})
			putAdaRuns(t, svc, "opencode", model)

			assert.Zero(t, acquired(t, s, place, newKey(t)).Model)
		})
	}

	// Control: the same gateway and harness give the key when the model names the provider the
	// gateway holds, so it is the model's provider that refuses, not the wiring.
	s, place, svc := gatewayAccess(t, "", []egresssocket.Model{
		{Provider: "anthropic", Secret: "ganthropic", Placeholder: "garam-secret-a"},
	})
	putAdaRuns(t, svc, "opencode", "anthropic/claude-sonnet-4-5")
	assert.Equal(t, access.Model{BaseURL: "http://egress/llm/ganthropic/"}, acquired(t, s, place, newKey(t)).Model)
}

// Antigravity signs in with a Google login alone and cannot be pointed at a base URL, so no model
// key reaches a bot on it, whatever the gateway holds (bot ADR 0096).
func TestAccessServer_GivesNoModelKeyToAnAntigravityBot(t *testing.T) {
	s, place, svc := gatewayAccess(t, "", []egresssocket.Model{
		{Provider: "anthropic", Secret: "ganthropic", Placeholder: "garam-secret-a"},
	})
	putAdaRuns(t, svc, "antigravity", "google/gemini-3-pro")

	key := newKey(t)
	assert.Zero(t, acquired(t, s, place, key).Model)

	// Control: the same gateway gives the key to a bot on a harness whose model names the provider
	// the gateway holds, so it is the harness that refuses, not the wiring.
	putAdaRuns(t, svc, "opencode", "anthropic/claude-sonnet-4-5")
	assert.Equal(t, access.Model{BaseURL: "http://egress/llm/ganthropic/"}, acquired(t, s, place, key).Model)
}

// The desktop gave ada and bob each a model key in the gateway: ada's workspace is labelled with ada
// alone, so the host sandbox sends it through ada's sockets, it binds no folder of the gateway's, and
// it is given ada's key and not bob's (bot ADR 0096 decision 5).
func TestAccessServer_GivesTheWorkspaceItsOwnBotsWayThroughTheGatewayAlone(t *testing.T) {
	s, place, provider, _ := socketAccess(t, v1alpha1.PlacePC, "")
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	require.NoError(t, egresssocket.WriteModels(dir, "bob", []egresssocket.Model{{Provider: "anthropic", Secret: "gbob", Placeholder: "garam-secret-bob"}}))
	require.NoError(t, egresssocket.WriteModels(dir, "ada", []egresssocket.Model{{Provider: "anthropic", Secret: "gada", Placeholder: "garam-secret-ada"}}))
	s.providers["container"].EgressGateway = dir
	key := newKey(t)

	ws := acquired(t, s, place, key)
	assert.Equal(t, access.Model{BaseURL: "http://egress/llm/gada/"}, ws.Model, "ada is named its own model")
	code, body := sessionTokens(t, s, place, key)
	require.Equal(t, http.StatusOK, code, "%s", body)
	var tokens access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &tokens))
	assert.Equal(t, access.Token{Token: "garam-secret-ada", ExpiresIn: modelKeyLife}, tokens.Model, "ada is given its own key")
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	assert.Equal(t, "ada", made[0].Spec.Labels[labelBot], "the host sandbox routes the workspace by this label")
	for _, d := range made[0].Spec.SocketDirs {
		assert.NotContains(t, d.Host, dir, "the workspace binds a folder of the gateway's")
	}
}
