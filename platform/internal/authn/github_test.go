package authn_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/platform/internal/authn"
)

// fakeGitHub answers GitHub's token endpoint for one code and verifier
// and its user endpoint for the token it issued.
type fakeGitHub struct {
	srv  *httptest.Server
	user map[string]any
	// userStatus is what the user endpoint answers, 200 unless set.
	userStatus int
}

const (
	githubCode     = "the-code"
	githubVerifier = "the-verifier-of-at-least-forty-three-characters-long"
	githubToken    = "gho_token"
)

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{user: map[string]any{"id": 583231, "login": "octocat", "name": "The Octocat"}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		if r.PostForm.Get("code") != githubCode || r.PostForm.Get("code_verifier") != githubVerifier ||
			r.PostForm.Get("client_id") != "client" || r.PostForm.Get("client_secret") != "secret" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": githubToken, "token_type": "bearer"})
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+githubToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if f.userStatus != 0 {
			w.WriteHeader(f.userStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(f.user)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) provider() authn.Provider {
	return authn.NewGitHubProvider(authn.GitHubConfig{
		ClientID: "client", ClientSecret: "secret", RedirectURL: "https://garam.example/auth/callback/github",
		Web: f.srv.URL, API: f.srv.URL,
	})
}

func TestGitHubProvider_AuthCodeURLCarriesTheStateAndAnS256Challenge(t *testing.T) {
	f := newFakeGitHub(t)
	raw := f.provider().AuthCodeURL("the-state", githubVerifier)

	u, err := url.Parse(raw)
	require.NoError(t, err)
	assert.Equal(t, f.srv.URL+"/login/oauth/authorize", u.Scheme+"://"+u.Host+u.Path)
	q := u.Query()
	assert.Equal(t, "the-state", q.Get("state"))
	assert.Equal(t, "client", q.Get("client_id"))
	assert.Equal(t, "S256", q.Get("code_challenge_method"))
	assert.NotEmpty(t, q.Get("code_challenge"))
	assert.Empty(t, q.Get("scope"), "the public profile needs no scope")
}

func TestGitHubProvider_ExchangeAssertsThePrefixedUserID(t *testing.T) {
	f := newFakeGitHub(t)
	id, err := f.provider().Exchange(t.Context(), githubCode, githubVerifier)
	require.NoError(t, err)
	assert.Equal(t, &authn.Identity{Subject: "github-583231", Nickname: "The Octocat"}, id)
	assert.Equal(t, "github", f.provider().Name())
}

func TestGitHubProvider_ExchangeNamesAUserWithoutANameByLogin(t *testing.T) {
	f := newFakeGitHub(t)
	f.user = map[string]any{"id": 7, "login": "octocat", "name": nil}
	id, err := f.provider().Exchange(t.Context(), githubCode, githubVerifier)
	require.NoError(t, err)
	assert.Equal(t, "octocat", id.Nickname)
}

func TestGitHubProvider_ExchangeRefuses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		verifier string
		user     map[string]any
		status   int
	}{
		{name: "a verifier the code was not issued for", verifier: "another-verifier"},
		{name: "a user without an id", user: map[string]any{"login": "ghost"}},
		{name: "a user the API does not answer", status: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeGitHub(t)
			if tc.user != nil {
				f.user = tc.user
			}
			f.userStatus = tc.status
			verifier := githubVerifier
			if tc.verifier != "" {
				verifier = tc.verifier
			}
			_, err := f.provider().Exchange(t.Context(), githubCode, verifier)
			assert.Equal(t, errorx.KindUnauthenticated, errorx.KindOf(err))
		})
	}
}
