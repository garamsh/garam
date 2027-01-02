package account_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// TestConnectionToken_AsksAsTheBotAndAnswersARefusalByItsStatusAlone
// holds that the token is asked at the bot's own path with its delegated
// token for iam:bot.secret-use, and that a refusal carries garam's
// status and none of what garam said.
func TestConnectionToken_AsksAsTheBotAndAnswersARefusalByItsStatusAlone(t *testing.T) {
	expires := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	var seen []string
	client, garam := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+path+" "+string(body))
		var asked struct{ Connection string }
		_ = json.Unmarshal(body, &asked)
		if asked.Connection != "mail" {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"kind":"forbidden","detail":"the allow list does not name grn:acme/iam/bot/keeper"}`)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "ya29.token", "expiresAt": expires,
			"hosts": []string{"gmail.googleapis.com"}, "header": map[string]string{"name": "Authorization", "scheme": "Bearer"},
			"kind": "Bearer", "user_agent_comment": "garam-bot=grn:acme/iam/bot/keeper; owner=grn:user/ada"})
	})
	p := account.RegisteredBots{Client: client}
	acting := registeredbot.Acting{Organization: "acme", Slug: "keeper"}

	token, err := p.ConnectionToken(t.Context(), acting, "mail")
	require.NoError(t, err)
	assert.Equal(t, account.ConnectionToken{AccessToken: "ya29.token", ExpiresAt: expires, Hosts: []string{"gmail.googleapis.com"},
		HeaderName: "Authorization", HeaderScheme: "Bearer",
		UserAgentComment: "garam-bot=grn:acme/iam/bot/keeper; owner=grn:user/ada", Kind: "Bearer"}, token)
	_, err = p.ConnectionToken(t.Context(), acting, "drive")
	refused, ok := errors.AsType[*account.TokenRefusal](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, http.StatusForbidden, refused.Status)
	assert.NotContains(t, err.Error(), "allow list")

	assert.Equal(t, []string{
		`POST /v1/orgs/acme/registered-bots/keeper/connections/token {"connection":"mail"}`,
		`POST /v1/orgs/acme/registered-bots/keeper/connections/token {"connection":"drive"}`,
	}, seen)
	assertScopes(t, garam, map[string]string{"POST /v1/orgs/acme/registered-bots/keeper/connections/token": "iam:bot.secret-use"})
}

func TestAppConnections_AnswersEachConnectionWithItsAllowListAndItsProvidersHosts(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		w.Header().Set("Content-Type", "application/json")
		switch path {
		case "/v1/orgs/acme/connection-providers":
			_ = json.NewEncoder(w).Encode(map[string]any{"providers": []map[string]any{
				{"id": "google", "displayName": "Google", "scopes": []string{}, "hosts": []string{"gmail.googleapis.com", "www.googleapis.com"}},
			}})
		case "/v1/orgs/acme/connections":
			_ = json.NewEncoder(w).Encode(map[string]any{"connections": []map[string]any{
				{"name": "mail", "provider": "google", "scopes": []string{}, "status": "connected", "connectedBy": "grn:user/u1",
					"connectedAt": time.Now(), "allowList": map[string]any{"allBots": false, "bots": []string{"grn:acme/iam/bot/keeper"}}},
				{"name": "old", "provider": "gone", "scopes": []string{}, "status": "connected", "connectedBy": "grn:user/u1",
					"connectedAt": time.Now(), "allowList": map[string]any{"allBots": true, "bots": []string{}}},
				{"name": "slack", "provider": "google", "scopes": []string{}, "status": "connected", "connectedBy": "grn:user/u1",
					"connectedAt": time.Now(), "allowList": map[string]any{"allBots": true, "bots": []string{}}, "tools": true},
			}})
		default:
			return false
		}
		return true
	}
	c := signedIn(t, f)

	conns, err := account.RegisteredBots{Client: c}.AppConnections(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []account.AppConnection{
		{Name: "mail", Bots: []string{"grn:acme/iam/bot/keeper"}, Hosts: []string{"gmail.googleapis.com", "www.googleapis.com"}},
		{Name: "old", AllBots: true, Bots: []string{}},
	}, conns, "garam calls slack itself and gives no token of it")
}

// TestWorkerConnections_AnswersOnlyThoseGaramCallsForAnyTurn holds that
// a connection whose token a PC takes, and one for a person's own asking
// alone, are none a worker can be given.
func TestWorkerConnections_AnswersOnlyThoseGaramCallsForAnyTurn(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, _ *http.Request, path string) bool {
		if path != "/v1/orgs/acme/connections" {
			return false
		}
		connection := func(name string, more map[string]any) map[string]any {
			c := map[string]any{"name": name, "provider": "slack", "scopes": []string{}, "status": "connected",
				"connectedBy": "grn:user/u1", "connectedAt": time.Now(),
				"allowList": map[string]any{"allBots": true, "bots": []string{}}}
			for k, v := range more {
				c[k] = v
			}
			return c
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"connections": []map[string]any{
			connection("team", map[string]any{"tools": true}),
			connection("mail", nil),
			connection("mine", map[string]any{"tools": true, "personOnly": true}),
		}})
		return true
	}
	client := signedIn(t, f)

	got, err := account.RegisteredBots{Client: client}.WorkerConnections(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "team", got[0].Name)
}
