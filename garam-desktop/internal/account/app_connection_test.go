package account_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
	"github.com/garamsh/garam/lib/session"
)

// TestConnectionToken_AsksAsTheBotAndAnswersARefusalByItsStatusAlone
// holds that the token is asked at the bot's own path with its own
// credential, and that a refusal carries garam's status and none of
// what garam said.
func TestConnectionToken_AsksAsTheBotAndAnswersARefusalByItsStatusAlone(t *testing.T) {
	expires := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer garam_rbt_keeper", r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api")+" "+string(body))
		var asked struct{ Connection string }
		_ = json.Unmarshal(body, &asked)
		if asked.Connection != "mail" {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"kind":"forbidden","detail":"the allow list does not name grn:acme/iam/bot/keeper"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "ya29.token", "expiresAt": expires,
			"hosts": []string{"gmail.googleapis.com"}, "header": map[string]string{"name": "Authorization", "scheme": "Bearer"}})
	}))
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	p := account.RegisteredBots{Client: account.New(session.New(account.App, srv.URL, path, srv.Client()))}
	acting := registeredbot.Acting{Organization: "acme", Slug: "keeper", Token: "garam_rbt_keeper"}

	token, err := p.ConnectionToken(t.Context(), acting, "mail")
	require.NoError(t, err)
	assert.Equal(t, tokenbroker.Token{AccessToken: "ya29.token", ExpiresAt: expires, Hosts: []string{"gmail.googleapis.com"},
		Header: tokenbroker.Header{Name: "Authorization", Scheme: "Bearer"}}, token)
	_, err = p.ConnectionToken(t.Context(), acting, "drive")
	refused, ok := errors.AsType[*tokenbroker.Refusal](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, http.StatusForbidden, refused.Status)
	assert.NotContains(t, err.Error(), "allow list")

	assert.Equal(t, []string{
		`POST /v1/orgs/acme/registered-bots/keeper/connections/token {"connection":"mail"}`,
		`POST /v1/orgs/acme/registered-bots/keeper/connections/token {"connection":"drive"}`,
	}, seen)
}

func TestConnections_AnswersEachConnectionWithItsAllowListAndItsProvidersHosts(t *testing.T) {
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
			}})
		default:
			return false
		}
		return true
	}
	c, _ := signedIn(t, f)

	conns, err := account.RegisteredBots{Client: c}.Connections(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []tokenbroker.Connection{
		{Name: "mail", Bots: []string{"grn:acme/iam/bot/keeper"}, Hosts: []string{"gmail.googleapis.com", "www.googleapis.com"}},
		{Name: "old", AllBots: true, Bots: []string{}},
	}, conns)
}
