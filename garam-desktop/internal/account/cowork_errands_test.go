package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// errandsAPI is the platform's errand routes as far as the desktop
// reaches them. The sign-in routes are shopAPI's.
type errandsAPI struct {
	signIn shopAPI
	sent   []string
}

func (a *errandsAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	if strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path) {
		a.signIn.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	body, _ := io.ReadAll(r.Body)
	if r.Method != http.MethodGet {
		a.sent = append(a.sent, r.Method+" "+path+" "+string(body))
	}
	switch {
	case strings.HasPrefix(path, "/v1/me/errands/"):
		_ = json.NewEncoder(w).Encode(map[string]any{"page": "p", "title": "Plans", "status": "todo", "stage": "yours",
			"assignee": apiPerson("u-1"), "requestedBy": apiPerson("u-9"), "moves": []any{"start"}, "questions": 1,
			"last": map[string]any{"id": "m1", "by": apiPerson("u-9"), "at": placedAt, "move": "give"}})
	case path == "/v1/me/bots":
		_ = json.NewEncoder(w).Encode(map[string]any{"bots": []any{
			map[string]any{"grn": "grn:root/iam/bot/1", "name": "haru", "createdAt": placedAt, "status": "working", "pcName": "study",
				"look": map[string]any{"color": "teal", "head": "cap"}},
			map[string]any{"grn": "grn:root/iam/bot/2", "name": "sam", "createdAt": placedAt, "switchedOffAt": placedAt},
		}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (a *errandsAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	client := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, client, srv)
	return client
}

func TestErrandBots_SaysWhichAreOffAndWhatTheyAreAt(t *testing.T) {
	c := (&errandsAPI{}).client(t)

	bots, err := c.ErrandBots(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []document.ErrandBot{
		{GRN: "grn:root/iam/bot/1", Name: "haru", Status: "working", PC: "study", Look: &document.BotLook{Color: "teal", Head: "cap"}},
		{GRN: "grn:root/iam/bot/2", Name: "sam", Off: true},
	}, bots)
}

func TestOrgAnswerErrand_SendsTheOneAnswerGiven(t *testing.T) {
	api := &errandsAPI{}
	c := api.client(t)
	const id, path = "0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11", "POST /v1/me/errands/0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11/questions/q1/answer "
	button := 0

	for _, draft := range []document.ErrandAnswerDraft{
		{Press: "let"}, {Button: &button}, {Words: "Ask the carrier"},
	} {
		task, err := c.OrgAnswerErrand(t.Context(), id, "q1", draft)
		require.NoError(t, err)
		assert.Equal(t, "p", task.Page)
	}

	require.Len(t, api.sent, 3)
	for i, body := range []string{`{"press":"let"}`, `{"button":0}`, `{"words":"Ask the carrier"}`} {
		assert.JSONEq(t, body, strings.TrimPrefix(api.sent[i], path))
	}
}

func TestOrgRestartErrand_SendsTheRunThatStopped(t *testing.T) {
	api := &errandsAPI{}
	c := api.client(t)

	_, err := c.OrgRestartErrand(t.Context(), "0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11", 3)

	require.NoError(t, err)
	require.Len(t, api.sent, 1)
	assert.JSONEq(t, `{"run":3}`, strings.TrimPrefix(api.sent[0], "POST /v1/me/errands/0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11/restart "))
}
