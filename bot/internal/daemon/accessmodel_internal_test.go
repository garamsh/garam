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
func gatewayAccess(t *testing.T, permissions string, models []egresssocket.Model) (*accessServer, *onePlace) {
	t.Helper()
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, permissions)
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	if models != nil {
		require.NoError(t, egresssocket.WriteModels(dir, "ada", models))
	}
	s.providers["container"].EgressGateway = dir
	return s, place
}

// The desktop gave ada an Anthropic key in the gateway: ada's claude-code reaches the gateway's LLM
// listener with the key's placeholder, and the key's value never reaches the place (bot ADR 0096).
func TestAccessServer_NamesTheGatewaysListenerAndThePlaceholderOfTheBotsModelKey(t *testing.T) {
	s, place := gatewayAccess(t, "", []egresssocket.Model{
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

func TestAccessServer_NamesNoModelWhereTheBotHasNoKeyOfItsHarnesssModelAPI(t *testing.T) {
	for name, models := range map[string][]egresssocket.Model{
		"no list":         nil,
		"another API's":   {{Provider: "openai", Secret: "gopenai", Placeholder: "garam-secret-o"}},
		"an empty answer": {},
	} {
		t.Run(name, func(t *testing.T) {
			s, place := gatewayAccess(t, "", models)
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
