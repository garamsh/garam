package app_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/session"
)

// platform is garam's public API as far as placing a bot reaches it:
// the device grant, who is signed in and the person's own declarations.
type platform struct {
	mu    sync.Mutex
	calls []string
	posts []json.RawMessage
}

func (p *platform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	w.Header().Set("Content-Type", "application/json")
	p.mu.Lock()
	p.calls = append(p.calls, r.Method+" "+path)
	p.mu.Unlock()
	switch {
	case path == "/v1/auth/device":
		_, _ = w.Write([]byte(`{"device_code":"d","user_code":"A","verification_uri":"/device","verification_uri_complete":"/device?code=A","expires_in":600,"interval":0}`))
	case path == "/v1/auth/device/token":
		_, _ = w.Write([]byte(`{"access_token":"t","token_type":"Bearer","expires_in":3600,"refresh_token":"r","refresh_token_expires_in":86400}`))
	case path == "/v1/me":
		_, _ = w.Write([]byte(`{"grn":"grn:root/iam/user/117","nickname":"sam"}`))
	case path == "/v1/me/default-cluster/declarations" && r.Method == http.MethodGet:
		p.mu.Lock()
		list := []map[string]any{}
		for i, object := range p.posts {
			list = append(list, map[string]any{"id": "decl-" + strconv.Itoa(i+1), "instance": "i", "generation": 1,
				"object": object, "createdAt": "2026-12-13T00:00:00Z", "updatedAt": "2026-12-13T00:00:00Z"})
		}
		p.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"declarations": list})
	case path == "/v1/me/default-cluster/declarations" && r.Method == http.MethodPost:
		var body struct {
			Object json.RawMessage `json:"object"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		p.mu.Lock()
		p.posts = append(p.posts, body.Object)
		p.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"decl-1","instance":"i","generation":1,"object":{},"createdAt":"2026-12-13T00:00:00Z","updatedAt":"2026-12-13T00:00:00Z"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func signedInTo(t *testing.T, p *platform) *account.Client {
	t.Helper()
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	c := account.New(session.New(account.App, srv.URL, t.TempDir()+"/session.json", srv.Client()))
	_, err := c.StartSignIn(t.Context())
	require.NoError(t, err)
	require.NoError(t, c.FinishSignIn(t.Context()))
	return c
}

func TestClusterPlace_SendsTheBotInThePersonsNamespaceAndAnswersWhatStayed(t *testing.T) {
	daemon := serveReference(t)
	require.NoError(t, daemon.AddFile([]byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira","namespace":"default"},`+
		`"spec":{"persona":{"role":"Lead"},"agent":{"harness":"claude-code"},"permissions":{"secrets":["token/key"]}}}`)))
	api := &platform{}
	service := app.NewClusterService(place.New(nil), signedInTo(t, api))

	placed, err := service.Place(t.Context(), "mira")

	require.NoError(t, err)
	assert.Equal(t, account.ClusterBot{Name: "mira", Generation: 1}, placed.Bot)
	assert.Equal(t, []string{place.NotHostedSecrets}, placed.NotHosted)
	require.Len(t, api.posts, 1)
	assert.JSONEq(t, `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira","namespace":"user-117"},`+
		`"spec":{"persona":{"role":"Lead"},"agent":{"harness":"claude-code"}}}`, string(api.posts[0]))
}

func TestClusterPlace_SendsNothingForABotThisPCDoesNotHold(t *testing.T) {
	serveReference(t)
	api := &platform{}
	service := app.NewClusterService(place.New(nil), signedInTo(t, api))

	_, err := service.Place(t.Context(), "ghost")

	require.Error(t, err)
	assert.ErrorIs(t, err, place.ErrNotFound)
	assert.Empty(t, api.posts)
	for _, call := range api.calls {
		assert.NotContains(t, call, "default-cluster", "no request reached the cluster's route")
	}
}

func TestClusterBotsAndRemove_ReadAndDeleteThroughTheAccount(t *testing.T) {
	serveReference(t)
	api := &platform{}
	service := app.NewClusterService(place.New(nil), signedInTo(t, api))

	bots, err := service.Bots(t.Context())
	require.NoError(t, err)
	assert.Empty(t, bots)
	require.NoError(t, service.Remove(t.Context(), "mira"), "a bot that is not there is already gone")
}
