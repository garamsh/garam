package account_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// signedInTo is a client signed in to the fake garam, which answers the
// routes of answers as they say.
func signedInTo(t *testing.T, answers map[string]func(http.ResponseWriter)) *account.Client {
	t.Helper()
	garam := newFake()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answer, ok := answers[r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api")]; ok {
			answer(w)
			return
		}
		garam.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	c := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, c, srv)
	return c
}

func repliesWith(body any) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
}

func repliesStatus(code int) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { w.WriteHeader(code) }
}

var added = time.Date(2026, 12, 3, 4, 5, 6, 0, time.UTC)

func TestSignInWays_ReadsTheWaysThePasswordAndWhatCanBeAdded(t *testing.T) {
	c := signedInTo(t, map[string]func(http.ResponseWriter){
		"GET /v1/me/sign-ins": repliesWith(map[string]any{"ways": []map[string]any{
			{"kind": "email", "addedAt": added, "current": true},
		}}),
		"GET /v1/me": repliesWith(map[string]any{
			"grn": "grn:user:u-1", "nickname": "sam", "hasPassword": true,
		}),
		"GET /v1/auth/providers": repliesWith([]string{"google", "email"}),
	})

	got, err := c.SignInWays(t.Context())

	require.NoError(t, err)
	assert.Equal(t, account.SignInWays{
		Ways:      []account.SignInWay{{Kind: "email", AddedAt: added}},
		Password:  true,
		Providers: []string{"google", "email"},
	}, got)
}

func TestSignInWays_OffersNothingWhereGaramDoesNotSayWhatItCanAdd(t *testing.T) {
	c := signedInTo(t, map[string]func(http.ResponseWriter){
		"GET /v1/me/sign-ins":    repliesWith(map[string]any{"ways": []any{}}),
		"GET /v1/me":             repliesWith(map[string]any{"grn": "grn:user:u-1", "nickname": "sam"}),
		"GET /v1/auth/providers": repliesStatus(http.StatusInternalServerError),
	})

	got, err := c.SignInWays(t.Context())

	require.NoError(t, err)
	assert.Empty(t, got.Providers)
	assert.False(t, got.Password)
}

func TestSessions_ReadsEachSignIn(t *testing.T) {
	c := signedInTo(t, map[string]func(http.ResponseWriter){
		"GET /v1/me/sessions": repliesWith([]map[string]any{
			{"id": "a", "kind": "cli", "name": "desk", "createdAt": added, "expiresAt": added, "lastUsedAt": added, "current": true},
			{"id": "b", "kind": "browser", "createdAt": added, "expiresAt": added, "current": false},
		}),
	})

	got, err := c.Sessions(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []account.Session{
		{ID: "a", Name: "desk", CreatedAt: added, UsedAt: &added, Current: true},
		{ID: "b", Browser: true, CreatedAt: added},
	}, got)
}

func TestRevokeSession_CountsOneAlreadyGoneAsSignedOut(t *testing.T) {
	c := signedInTo(t, map[string]func(http.ResponseWriter){
		"DELETE /v1/me/sessions/ended": repliesStatus(http.StatusNoContent),
		"DELETE /v1/me/sessions/gone":  repliesStatus(http.StatusNotFound),
		"DELETE /v1/me/sessions/kept":  repliesStatus(http.StatusInternalServerError),
	})

	assert.NoError(t, c.RevokeSession(t.Context(), "ended"))
	assert.NoError(t, c.RevokeSession(t.Context(), "gone"))
	assert.Error(t, c.RevokeSession(t.Context(), "kept"))
}
