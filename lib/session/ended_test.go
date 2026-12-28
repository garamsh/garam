package session_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// kept is a session whose file holds an access token with time left, and
// whose platform refuses that token and answers a refresh with refresh.
func kept(t *testing.T, refresh http.HandlerFunc) *session.Session {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/device/token", refresh)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s := session.New(session.App{}, srv.URL, filepath.Join(t.TempDir(), "credentials"), srv.Client())
	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		f.Endpoints[s.Endpoint] = &session.Entry{
			AccessToken: "access", AccessExpiresAt: time.Now().Add(time.Hour), RefreshToken: "refresh", Person: "ada",
		}
		return true, nil
	}))
	return s
}

// refused calls garam once, which answers 401.
func refused(t *testing.T, s *session.Session) {
	t.Helper()
	client, err := s.SignedIn(t.Context())
	require.NoError(t, err)
	resp, err := client.MeWithResponse(t.Context())
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode())
}

func TestSession_EndsWhereGaramRefusesTheTokenAndItsRefresh(t *testing.T) {
	s := kept(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	})
	ended, err := s.Ended()
	require.NoError(t, err)
	require.False(t, ended, "control")

	refused(t, s)
	_, err = s.Bearer(t.Context())

	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated), "got %v", err)
	ended, err = s.Ended()
	require.NoError(t, err)
	assert.True(t, ended)
	assert.False(t, signedIn(t, s))
	person, err := s.Person()
	require.NoError(t, err)
	assert.Equal(t, "ada", person, "who was signed in stays")
}

func TestSession_StaysWhereTheRefreshIsNotAnswered(t *testing.T) {
	s := kept(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })

	refused(t, s)
	_, err := s.Bearer(t.Context())

	assert.True(t, errorx.IsKind(err, errorx.KindUnavailable), "got %v", err)
	ended, err := s.Ended()
	require.NoError(t, err)
	assert.False(t, ended)
	assert.True(t, signedIn(t, s))
}
