package session_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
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

// held is the access token s's file holds.
func held(t *testing.T, s *session.Session) string {
	t.Helper()
	var token string
	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		token = f.Endpoints[s.Endpoint].AccessToken
		return false, nil
	}))
	return token
}

// hold writes an access token with time left over the one s holds, as a
// refresh of another process does.
func hold(t *testing.T, s *session.Session, token string) {
	t.Helper()
	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		f.Endpoints[s.Endpoint].AccessToken = token
		return true, nil
	}))
}

// markEnded writes what a refused refresh leaves.
func markEnded(t *testing.T, s *session.Session) {
	t.Helper()
	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		f.Endpoints[s.Endpoint].Ended = true
		return true, nil
	}))
	ended, err := s.Ended()
	require.NoError(t, err)
	require.True(t, ended, "control")
}

func TestSession_ForgetsThatItEndedAtTheNextDeviceSignIn(t *testing.T) {
	now := time.Now()
	s, _ := newSession(t, &now)
	signIn(t, s)
	markEnded(t, s)

	signIn(t, s)

	ended, err := s.Ended()
	require.NoError(t, err)
	assert.False(t, ended)
}

func TestSession_ForgetsThatItEndedAtTheNextBrowserSignIn(t *testing.T) {
	s, srv := nativeSession(t, issuertest.New())
	sign := func() {
		a, err := s.Authorize(t.Context())
		require.NoError(t, err)
		_, err = issuertest.Approve(srv.Client(), a.URL)
		require.NoError(t, err)
		require.NoError(t, s.Complete(bounded(t), a))
	}
	sign()
	markEnded(t, s)

	sign()

	ended, err := s.Ended()
	require.NoError(t, err)
	assert.False(t, ended)
}

func TestSession_KeepsATokenRenewedSinceTheOneRefused(t *testing.T) {
	s := kept(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	client, err := s.SignedIn(t.Context())
	require.NoError(t, err)
	hold(t, s, "renewed")

	resp, err := client.MeWithResponse(t.Context())
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode())

	assert.Equal(t, "renewed", held(t, s))
}

func TestSession_DropsOneRefusedTokenAMinute(t *testing.T) {
	s := kept(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	now := time.Now()
	s.Now = func() time.Time { return now }
	refused(t, s)
	require.Empty(t, held(t, s), "control")
	hold(t, s, "next")

	now = now.Add(59 * time.Second)
	refused(t, s)
	assert.Equal(t, "next", held(t, s))

	now = now.Add(time.Second)
	refused(t, s)
	assert.Empty(t, held(t, s))
}

// A drop that could not be written does not count against the minute.
func TestSession_DropsAtTheNextRefusalWhereTheFileWasNotWritten(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes a directory that says it may not be")
	}
	s := kept(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	dir := filepath.Dir(s.Store.Path)
	client, err := s.SignedIn(t.Context())
	require.NoError(t, err)
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	_, err = client.MeWithResponse(t.Context())
	require.NoError(t, err)
	require.NoError(t, os.Chmod(dir, 0o700))
	require.Equal(t, "access", held(t, s), "control: it was not written")

	refused(t, s)

	assert.Empty(t, held(t, s))
}
