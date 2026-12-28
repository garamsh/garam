package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// app is a client that is not the CLI, so a message or a name the
// library took from the CLI would not match it.
var app = session.App{Name: "test client", SignIn: "sign in again here"}

// platform answers the device grant as garam's does: each poll the
// next of polls, then ada's tokens; each refresh spends its token for
// the next pair. It records when each poll arrived.
type platform struct {
	mu       sync.Mutex
	polls    []string
	at       []time.Time
	refresh  string
	issued   int
	loggedIn map[string]bool
	names    []string
}

func (p *platform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = r.ParseForm()
	answer := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	tokens := func() {
		p.issued++
		p.refresh = "refresh-" + strconv.Itoa(p.issued)
		access := "access-" + strconv.Itoa(p.issued)
		p.loggedIn[access] = true
		answer(200, map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 3600,
			"refresh_token": p.refresh, "refresh_token_expires_in": 30 * 86400})
	}
	switch r.URL.Path {
	case "/api/v1/auth/device":
		if r.Form.Get("client_id") != "garam-cli" || r.Form.Get("client_name") == "" {
			answer(400, map[string]string{"error": "invalid_client"})
			return
		}
		p.names = append(p.names, r.Form.Get("client_name"))
		answer(200, map[string]any{"device_code": "dc", "user_code": "ABCD-EFGH", "verification_uri": "/device",
			"verification_uri_complete": "/device?code=ABCD-EFGH", "expires_in": 600, "interval": 0})
	case "/api/v1/auth/device/token":
		switch r.Form.Get("grant_type") {
		case "urn:ietf:params:oauth:grant-type:device_code":
			p.at = append(p.at, time.Now())
			if len(p.polls) > 0 {
				refusal := p.polls[0]
				p.polls = p.polls[1:]
				answer(400, map[string]string{"error": refusal})
				return
			}
			tokens()
		case "refresh_token":
			if r.Form.Get("refresh_token") != p.refresh {
				answer(400, map[string]string{"error": "invalid_grant"})
				return
			}
			tokens()
		}
	case "/api/v1/auth/logout":
		delete(p.loggedIn, r.Header.Get("Authorization")[len("Bearer "):])
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newSession(t *testing.T, now *time.Time, polls ...string) (*session.Session, *platform) {
	t.Helper()
	p := &platform{loggedIn: map[string]bool{}, polls: polls}
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	s := session.New(app, srv.URL, filepath.Join(t.TempDir(), "garam", "credentials"), srv.Client())
	s.Now = func() time.Time { return *now }
	s.SlowDown = 50 * time.Millisecond
	return s, p
}

func signIn(t *testing.T, s *session.Session) {
	t.Helper()
	code, err := s.Start(context.Background())
	require.NoError(t, err)
	require.NoError(t, s.Wait(context.Background(), code))
}

// TestSession_SignsInByTheDeviceGrantAndKeepsTheSessionOwnersOnly
// polls past a pending answer, and keeps the tokens in a file only
// its owner can read, in a directory only its owner can enter.
func TestSession_SignsInByTheDeviceGrantAndKeepsTheSessionOwnersOnly(t *testing.T) {
	now := time.Now()
	s, _ := newSession(t, &now, "authorization_pending")
	code, err := s.Start(context.Background())
	require.NoError(t, err)
	assert.Equal(t, s.Endpoint+"/device?code=ABCD-EFGH", s.VerificationURL(code))
	require.NoError(t, s.Wait(context.Background(), code))

	info, err := os.Stat(s.Store.Path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dir, err := os.Stat(filepath.Dir(s.Store.Path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
	bearer, err := s.Bearer(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "access-1", bearer)
}

// TestSession_SlowsDownWhenToldAndStopsOnTheToken: a slow_down moves
// the interval later before the next poll; the polls before it, at the
// code's own interval of zero, are the control.
func TestSession_SlowsDownWhenToldAndStopsOnTheToken(t *testing.T) {
	now := time.Now()
	s, p := newSession(t, &now, "authorization_pending", "slow_down")
	signIn(t, s)
	require.Len(t, p.at, 3)
	assert.Less(t, p.at[1].Sub(p.at[0]), 50*time.Millisecond)
	assert.GreaterOrEqual(t, p.at[2].Sub(p.at[1]), 50*time.Millisecond)
}

// TestSession_EndsTheGrantOnADenialOrALapse, each with its own kind.
func TestSession_EndsTheGrantOnADenialOrALapse(t *testing.T) {
	for refusal, kind := range map[string]errorx.Kind{
		"access_denied": errorx.KindPermissionDenied,
		"expired_token": errorx.KindDeadlineExceeded,
	} {
		now := time.Now()
		s, _ := newSession(t, &now, "authorization_pending", refusal)
		code, err := s.Start(context.Background())
		require.NoError(t, err)
		err = s.Wait(context.Background(), code)
		assert.True(t, errorx.IsKind(err, kind), "%s: %v", refusal, err)
	}
}

// TestSession_NamesTheClientAndTellsTheLapsedCodeHowToSignIn: the name
// the platform lists and the instruction a lapsed code gives are the
// app's, whatever app it is.
func TestSession_NamesTheClientAndTellsTheLapsedCodeHowToSignIn(t *testing.T) {
	now := time.Now()
	s, p := newSession(t, &now, "expired_token")
	code, err := s.Start(context.Background())
	require.NoError(t, err)
	require.Len(t, p.names, 1)
	assert.True(t, strings.HasPrefix(p.names[0], app.Name), p.names[0])
	err = s.Wait(context.Background(), code)
	require.Error(t, err)
	assert.Contains(t, err.Error(), app.SignIn+" again")
	assert.NotContains(t, err.Error(), "garam login")
}

// TestSession_RefreshesALapsingTokenOnce has the access token lapse,
// and the next bearer spend the refresh token for a new pair.
func TestSession_RefreshesALapsingTokenOnce(t *testing.T) {
	now := time.Now()
	s, p := newSession(t, &now)
	signIn(t, s)

	now = now.Add(time.Hour)
	bearer, err := s.Bearer(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "access-2", bearer)
	bearer, err = s.Bearer(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "access-2", bearer, "a live token is used as kept")
	assert.Equal(t, 2, p.issued)
}

// TestSession_IsNotSignedInWithoutALiveSession answers unauthenticated,
// naming the command that signs in, for no session, a spent refresh
// token, and a session past its refresh token's life.
func TestSession_IsNotSignedInWithoutALiveSession(t *testing.T) {
	now := time.Now()
	s, p := newSession(t, &now)
	_, err := s.Bearer(context.Background())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated))
	assert.Contains(t, err.Error(), app.SignIn)

	signIn(t, s)
	p.refresh = "spent elsewhere"
	now = now.Add(time.Hour)
	_, err = s.Bearer(context.Background())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated))

	now = now.Add(31 * 24 * time.Hour)
	_, err = s.Bearer(context.Background())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated))
}

// TestSession_LogoutRevokesAndKeepsTheOrganization forgets the tokens
// once the platform revoked them, and keeps the saved organization.
func TestSession_LogoutRevokesAndKeepsTheOrganization(t *testing.T) {
	now := time.Now()
	s, p := newSession(t, &now)
	signIn(t, s)
	require.NoError(t, s.SetOrg("acme"))
	signedIn, err := s.Logout(context.Background())
	require.NoError(t, err)
	assert.True(t, signedIn)
	assert.Empty(t, p.loggedIn)
	_, err = s.Bearer(context.Background())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated))
	org, err := s.Org()
	require.NoError(t, err)
	assert.Equal(t, "acme", org)
}

// TestStore_RefusesAFileOthersCanRead rather than using a person's
// session from it; the same file tightened again is read, which is the
// control.
func TestStore_RefusesAFileOthersCanRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	require.NoError(t, os.WriteFile(path, []byte(`{"endpoints":{"https://garam.sh":{"org":"acme"}}}`), 0o644))
	s := session.New(app, "https://garam.sh", path, nil)
	_, err := s.Org()
	assert.True(t, errorx.IsKind(err, errorx.KindFailedPrecondition))
	assert.ErrorContains(t, err, "readable by others")
	require.NoError(t, os.Chmod(path, 0o600))
	org, err := s.Org()
	require.NoError(t, err)
	assert.Equal(t, "acme", org)
}

// TestStore_ReadsTheFileFieldByField holds the format the file has
// kept since ADR-0120, so a session signed in before this package
// existed is still read.
func TestStore_ReadsTheFileFieldByField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	require.NoError(t, os.WriteFile(path, []byte(`{"endpoints":{"https://garam.sh":{
		"accessToken":"a","accessExpiresAt":"2030-01-01T00:00:00Z",
		"refreshToken":"r","refreshExpiresAt":"2030-02-01T00:00:00Z","org":"acme"}}}`), 0o600))
	s := session.New(app, "https://garam.sh", path, nil)
	s.Now = func() time.Time { return time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC) }
	bearer, err := s.Bearer(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "a", bearer)
	org, err := s.Org()
	require.NoError(t, err)
	assert.Equal(t, "acme", org)
}

// TestPath_FollowsXDGConfigHomeWhenItIsAbsolute, and falls back to
// ~/.config for a relative one, as the specification has it.
func TestPath_FollowsXDGConfigHomeWhenItIsAbsolute(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := session.Path("/etc/xdg-here")
	require.NoError(t, err)
	assert.Equal(t, "/etc/xdg-here/garam/credentials", got)
	got, err = session.Path("/etc/xdg-here", "desktop")
	require.NoError(t, err)
	assert.Equal(t, "/etc/xdg-here/garam/desktop/credentials", got)
	got, err = session.Path("relative")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".config", "garam", "credentials"), got)
}

// TestParseEndpoint_AcceptsAnOriginTheTokensMayCross: https anywhere,
// http to loopback alone, and an origin with nothing after it.
func TestParseEndpoint_AcceptsAnOriginTheTokensMayCross(t *testing.T) {
	for raw, want := range map[string]string{
		"https://garam.sh":       "https://garam.sh",
		"https://garam.sh/":      "https://garam.sh",
		"http://127.0.0.1:23148": "http://127.0.0.1:23148",
		"http://localhost:3000/": "http://localhost:3000",
		"http://[::1]:3000":      "http://[::1]:3000",
	} {
		got, err := session.ParseEndpoint(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got, raw)
	}
	for _, raw := range []string{
		"http://garam.sh", "ftp://garam.sh", "garam.sh", "https://garam.sh/api",
		"https://user@garam.sh", "https://garam.sh?x=1", "https://",
	} {
		_, err := session.ParseEndpoint(raw)
		assert.Error(t, err, raw)
	}
}

// TestVerificationURL_JoinsThePathTheAPIAnswersToTheEndpoint, and keeps
// an absolute URL as answered.
func TestVerificationURL_JoinsThePathTheAPIAnswersToTheEndpoint(t *testing.T) {
	s := session.New(app, "https://garam.sh", "", nil)
	assert.Equal(t, "https://garam.sh/device?code=BCDF-GHJK",
		s.VerificationURL(&platformsdk.DeviceCode{VerificationUriComplete: "/device?code=BCDF-GHJK"}))
	assert.Equal(t, "https://other.example/device",
		s.VerificationURL(&platformsdk.DeviceCode{VerificationUriComplete: "https://other.example/device"}))
}

// TestStore_UpdateWaitsForTheLockHolder: a second Update does not run
// its change while the first still holds the lock, and runs once the
// first is done, which is what keeps one refresh token spent once.
func TestStore_UpdateWaitsForTheLockHolder(t *testing.T) {
	store := session.Store{Path: filepath.Join(t.TempDir(), "credentials")}
	inside, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- store.Update(func(*session.File) (bool, error) {
			close(inside)
			<-release
			return false, nil
		})
	}()
	<-inside

	entered := make(chan struct{})
	second := make(chan error, 1)
	go func() {
		second <- store.Update(func(*session.File) (bool, error) {
			close(entered)
			return false, nil
		})
	}()
	select {
	case <-entered:
		t.Fatal("the second Update ran while the first held the lock")
	case <-time.After(200 * time.Millisecond):
	}

	close(release)
	require.NoError(t, <-first)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the second Update did not run after the first released the lock")
	}
	require.NoError(t, <-second)
}

// TestSession_DisconnectForgetsTheTokensWhereTheIssuerCannotBeReached
// holds that a device that cannot revoke its session is still cut off
// here; the same device that can reach the issuer is the control.
func TestSession_DisconnectForgetsTheTokensWhereTheIssuerCannotBeReached(t *testing.T) {
	now := time.Now()
	reached, p := newSession(t, &now)
	signIn(t, reached)
	revoked, err := reached.Disconnect(context.Background())
	require.NoError(t, err)
	assert.True(t, revoked)
	assert.Empty(t, p.loggedIn)

	cut, _ := newSession(t, &now)
	signIn(t, cut)
	cut.HTTP = &http.Client{Transport: refusing{}}
	revoked, err = cut.Disconnect(context.Background())
	assert.Error(t, err)
	assert.False(t, revoked)
	_, err = cut.Bearer(context.Background())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated), "the tokens are gone though the issuer was not told")
}

// refusing is a transport that reaches nothing.
type refusing struct{}

func (refusing) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to the issuer")
}

// The lock is held while a refresh waits for the platform.
func TestStore_StopsWaitingForTheLockWhereItsContextEnds(t *testing.T) {
	dir := t.TempDir()
	for name, store := range map[string]session.Store{
		"a file":               {Path: filepath.Join(dir, "credentials")},
		"a vault":              {Vault: session.NewMemoryVault()},
		"a vault several hold": {Vault: session.NewMemoryVault(), LockPath: filepath.Join(dir, "lock")},
	} {
		t.Run(name, func(t *testing.T) {
			held, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
			go func() {
				done <- store.Update(func(*session.File) (bool, error) { close(held); <-release; return false, nil })
			}()
			<-held
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()

			err := store.UpdateContext(ctx, func(*session.File) (bool, error) {
				assert.Fail(t, "it had a lock another holds")
				return false, nil
			})

			require.ErrorIs(t, err, context.DeadlineExceeded)
			assert.True(t, errorx.IsKind(err, errorx.KindUnavailable))
			close(release)
			require.NoError(t, <-done)
			require.NoError(t, store.UpdateContext(t.Context(), func(*session.File) (bool, error) { return false, nil }))
		})
	}
}

// waiting answers a refresh once it is let go, and each other call at once.
type waiting struct {
	next    http.RoundTripper
	reached chan struct{}
	goOn    chan struct{}
}

func (w waiting) RoundTrip(r *http.Request) (*http.Response, error) {
	w.reached <- struct{}{}
	select {
	case <-w.goOn:
		return w.next.RoundTrip(r)
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
}

// The refresh token is spent once the platform has it: a caller that gives
// up does not lose the next one, and one never answered ends by itself.
func TestBearer_ARefreshOutlivesItsCallerAndEndsByItself(t *testing.T) {
	now := time.Now()
	s, _ := newSession(t, &now)
	signIn(t, s)
	now = now.Add(2 * time.Hour)
	w := waiting{next: s.HTTP.Transport, reached: make(chan struct{}, 1), goOn: make(chan struct{})}
	if w.next == nil {
		w.next = http.DefaultTransport
	}
	s.HTTP = &http.Client{Transport: w}

	ctx, cancel := context.WithCancel(t.Context())
	got := make(chan error, 1)
	go func() { _, err := s.Bearer(ctx); got <- err }()
	<-w.reached
	cancel()
	close(w.goOn)
	require.NoError(t, <-got)
	_, err := s.Bearer(t.Context())
	require.NoError(t, err, "the next tokens are kept")

	now = now.Add(2 * time.Hour)
	w.goOn = make(chan struct{})
	s.HTTP, s.RenewLimit = &http.Client{Transport: w}, 50*time.Millisecond
	ctx = bounded(t)
	_, err = s.Bearer(ctx)
	assert.True(t, errorx.IsKind(err, errorx.KindUnavailable), "%v", err)
	assert.NoError(t, ctx.Err(), "it ended by itself")
}

// A process that ends waits for a refresh the platform has, whose lost
// answer signs the person out, and starts none it would have to wait for.
func TestClose_WaitsForARefreshUnderWayAndLetsNoneStart(t *testing.T) {
	now := time.Now()
	s, _ := newSession(t, &now)
	signIn(t, s)
	w := waiting{next: http.DefaultTransport, reached: make(chan struct{}, 1), goOn: make(chan struct{})}
	if s.HTTP.Transport != nil {
		w.next = s.HTTP.Transport
	}
	s.HTTP = &http.Client{Transport: w}
	now = now.Add(2 * time.Hour)

	ended, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := s.Bearer(ended)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, w.reached, "a caller that ended starts no refresh")

	got, closed := make(chan error, 1), make(chan struct{})
	go func() { _, err := s.Bearer(t.Context()); got <- err }()
	<-w.reached
	go func() { s.Close(); close(closed) }()
	select {
	case <-closed:
		require.Fail(t, "the refresh is under way")
	case <-time.After(50 * time.Millisecond):
	}
	close(w.goOn)
	<-closed
	require.NoError(t, <-got)
	_, err = s.Bearer(t.Context())
	require.NoError(t, err, "the next tokens are kept, and need no refresh yet")

	now = now.Add(2 * time.Hour)
	_, err = s.Bearer(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnavailable), "%v", err)
	assert.Empty(t, w.reached)
	s.Close()
}

// A platform asking to wait is told as for how long, and any other
// answer no case reads by its status.
func TestSession_SaysHowLongAPlatformAskingToWaitAsks(t *testing.T) {
	for _, c := range []struct {
		status           int
		after, code, say string
	}{
		{http.StatusTooManyRequests, "90", "session.try_later", "try again in 2 minutes"},
		{http.StatusTooManyRequests, "1", "session.try_later", "try again in 1 minute"},
		{http.StatusTooManyRequests, "", "", "429"},
		{http.StatusServiceUnavailable, "90", "", "503"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", c.after)
			w.WriteHeader(c.status)
		}))
		t.Cleanup(srv.Close)
		s := session.New(app, srv.URL, filepath.Join(t.TempDir(), "garam", "credentials"), srv.Client())

		_, err := s.Start(context.Background())

		require.ErrorContains(t, err, c.say)
		code, _, _ := errorx.CodeOf(err)
		assert.Equal(t, c.code, code, "%d %q", c.status, c.after)
	}
}

// A refresh that garam does not answer holds the session, which a
// disconnect with a time limit is not to wait for.
func TestSession_DisconnectGivesUpARefreshUnderWayWhereItsContextEnds(t *testing.T) {
	now := time.Now()
	s, _ := newSession(t, &now)
	signIn(t, s)
	asked := make(chan struct{}, 8)
	s.HTTP = &http.Client{Transport: hanging{asked: asked}}
	s.RenewLimit = 20 * time.Second
	now = now.Add(2 * time.Hour)
	renewed := make(chan error, 1)
	go func() {
		_, err := s.Bearer(context.Background())
		renewed <- err
	}()
	<-asked
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	began := time.Now()

	revoked, err := s.Disconnect(ctx)

	assert.Less(t, time.Since(began), 5*time.Second)
	assert.Error(t, err)
	assert.False(t, revoked)
	assert.Error(t, <-renewed)
	assert.False(t, signedIn(t, s))
}

// hanging is a transport that answers nothing until the request is
// given up.
type hanging struct{ asked chan struct{} }

func (h hanging) RoundTrip(r *http.Request) (*http.Response, error) {
	h.asked <- struct{}{}
	<-r.Context().Done()
	return nil, r.Context().Err()
}
