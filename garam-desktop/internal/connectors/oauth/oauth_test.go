package oauth_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/oauth"
)

const (
	deviceCode = "3584d83530557fdd1f46af8289938c8ef79f9dc5"
	access     = "gho_access-token-value"
	refresh    = "ghr_refresh-token-value"
)

// authServer is a fake authorization server answering as GitHub does:
// an OAuth error with status 200. Each ask for the token takes the next
// of answers; the last repeats.
type authServer struct {
	*httptest.Server

	mu      sync.Mutex
	answers []map[string]any
	forms   []url.Values
}

func serve(t *testing.T, answers ...map[string]any) *authServer {
	t.Helper()
	s := &authServer{answers: answers}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/device/code", func(w http.ResponseWriter, r *http.Request) {
		s.note(t, r)
		write(w, map[string]any{
			"device_code": deviceCode, "user_code": "WDJB-MJHT",
			"verification_uri": "https://github.com/login/device", "expires_in": 900, "interval": 5,
		})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		s.note(t, r)
		s.mu.Lock()
		next := s.answers[0]
		if len(s.answers) > 1 {
			s.answers = s.answers[1:]
		}
		s.mu.Unlock()
		write(w, next)
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *authServer) note(t *testing.T, r *http.Request) {
	assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))
	assert.Equal(t, "application/json", r.Header.Get("Accept"))
	require.NoError(t, r.ParseForm())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forms = append(s.forms, r.PostForm)
}

func write(w http.ResponseWriter, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func (s *authServer) provider() connectors.Provider {
	return connectors.Provider{
		Key: "github", Name: "GitHub", ServerURL: "https://api.githubcopilot.com/mcp/",
		ClientID: "Ov23liYHx1pem41sWsLt", DeviceURL: s.URL + "/login/device/code",
		TokenURL: s.URL + "/login/oauth/access_token", Scopes: []string{"repo", "read:org", "read:user"},
	}
}

// clock is a clock that moves only when the wait sleeps.
type clock struct {
	start, now time.Time
	slept      []time.Duration
}

func (c *clock) client(s *authServer) oauth.Client {
	client := oauth.New()
	client.HTTP = s.Client()
	client.HTTP.CheckRedirect = oauth.New().HTTP.CheckRedirect
	client.Now = func() time.Time { return c.now }
	client.Sleep = func(ctx context.Context, d time.Duration) error {
		c.slept = append(c.slept, d)
		c.now = c.now.Add(d)
		// A wait that would go on past every expiry ends here.
		if c.now.After(c.start.Add(time.Hour)) {
			return errors.New("waited an hour")
		}
		return ctx.Err()
	}
	return client
}

func newClock() *clock {
	start := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	return &clock{start: start, now: start}
}

var (
	pending  = map[string]any{"error": "authorization_pending"}
	slowDown = map[string]any{"error": "slow_down"}
	// slowerStill names a pace beyond the five seconds slow_down adds.
	slowerStill = map[string]any{"error": "slow_down", "interval": 20}
	granted     = map[string]any{"access_token": access, "refresh_token": refresh, "token_type": "bearer"}
)

func TestStart_AsksForTheCodesWithTheClientIDAndScopesOnly(t *testing.T) {
	s := serve(t, pending)
	c := newClock()

	d, err := c.client(s).Start(t.Context(), s.provider())

	require.NoError(t, err)
	assert.Equal(t, "WDJB-MJHT", d.UserCode)
	assert.Equal(t, "https://github.com/login/device", d.VerificationURI)
	assert.Equal(t, 5*time.Second, d.Interval)
	assert.Equal(t, c.now.Add(900*time.Second), d.ExpiresAt)
	assert.Equal(t, deviceCode, string(d.Code))
	require.Len(t, s.forms, 1)
	assert.Equal(t, url.Values{
		"client_id": {"Ov23liYHx1pem41sWsLt"},
		"scope":     {"repo read:org read:user"},
	}, s.forms[0])
}

func TestWait_AnswersTheTokensOnceTheOwnerApproves(t *testing.T) {
	s := serve(t, pending, slowDown, pending, slowerStill, granted)
	c := newClock()
	client := c.client(s)
	d, err := client.Start(t.Context(), s.provider())
	require.NoError(t, err)

	tokens, err := client.Wait(t.Context(), s.provider(), d)

	require.NoError(t, err)
	assert.Equal(t, connectors.Tokens{Access: access, Refresh: refresh}, tokens)
	// slow_down adds five seconds to the pace, or more where the
	// provider names more.
	assert.Equal(t, []time.Duration{
		5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second, 20 * time.Second,
	}, c.slept)
	asks := s.forms[1:]
	require.Len(t, asks, 5)
	for _, form := range asks {
		assert.Equal(t, url.Values{
			"client_id":   {"Ov23liYHx1pem41sWsLt"},
			"device_code": {deviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		}, form)
	}
}

func TestWait_ARefusalAtTheProviderIsRefused(t *testing.T) {
	s := serve(t, pending, map[string]any{"error": "access_denied"})
	c := newClock()
	client := c.client(s)
	d, err := client.Start(t.Context(), s.provider())
	require.NoError(t, err)

	_, err = client.Wait(t.Context(), s.provider(), d)

	require.ErrorIs(t, err, connectors.ErrSignInRefused)
}

func TestWait_EndsWhenTheCodesExpire(t *testing.T) {
	for name, answers := range map[string][]map[string]any{
		"the clock passes the expiry": {pending},
		"the provider says so":        {pending, map[string]any{"error": "expired_token"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, answers...)
			c := newClock()
			client := c.client(s)
			d, err := client.Start(t.Context(), s.provider())
			require.NoError(t, err)
			started := c.now

			_, err = client.Wait(t.Context(), s.provider(), d)

			require.ErrorIs(t, err, connectors.ErrSignInExpired)
			assert.False(t, c.now.After(started.Add(900*time.Second)), "waited past the expiry")
		})
	}
}

// The control of the expiry: the same wait, approved before the codes
// expire, answers tokens.
func TestWait_ApprovedJustBeforeTheExpiryAnswersTheTokens(t *testing.T) {
	answers := make([]map[string]any, 0, 180)
	for range 178 {
		answers = append(answers, pending)
	}
	s := serve(t, append(answers, granted)...)
	c := newClock()
	client := c.client(s)
	d, err := client.Start(t.Context(), s.provider())
	require.NoError(t, err)

	tokens, err := client.Wait(t.Context(), s.provider(), d)

	require.NoError(t, err)
	assert.Equal(t, connectors.Token(access), tokens.Access)
}

func TestWait_ACancelledWaitEndsCancelled(t *testing.T) {
	s := serve(t, pending)
	c := newClock()
	client := c.client(s)
	d, err := client.Start(t.Context(), s.provider())
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = client.Wait(ctx, s.provider(), d)

	require.ErrorIs(t, err, context.Canceled)
}

func TestWait_AnOtherErrorIsAFailureThatHoldsNoCode(t *testing.T) {
	s := serve(t, map[string]any{"error": "device_flow_disabled", "error_description": "Device Flow must be enabled"})
	c := newClock()
	client := c.client(s)
	d, err := client.Start(t.Context(), s.provider())
	require.NoError(t, err)

	_, err = client.Wait(t.Context(), s.provider(), d)

	require.ErrorIs(t, err, connectors.ErrSignInFailed)
	assert.Contains(t, err.Error(), "device_flow_disabled")
	assert.NotContains(t, err.Error(), deviceCode)
	assert.NotContains(t, fmt.Sprintf("%v %+v", d, d), deviceCode)
}

func TestRefresh_ExchangesTheRefreshTokenForNewTokens(t *testing.T) {
	s := serve(t, map[string]any{"access_token": "gho_new", "refresh_token": "ghr_new", "token_type": "bearer"})

	tokens, err := newClock().client(s).Refresh(t.Context(), s.provider(), refresh)

	require.NoError(t, err)
	assert.Equal(t, connectors.Tokens{Access: "gho_new", Refresh: "ghr_new"}, tokens)
	require.Len(t, s.forms, 1)
	assert.Equal(t, url.Values{
		"client_id":     {"Ov23liYHx1pem41sWsLt"},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refresh},
	}, s.forms[0])
}

func TestRefresh_ARefreshTokenNoLongerAcceptedNeedsSigningInAgain(t *testing.T) {
	for _, code := range []string{"bad_refresh_token", "invalid_grant"} {
		t.Run(code, func(t *testing.T) {
			s := serve(t, map[string]any{"error": code})

			_, err := newClock().client(s).Refresh(t.Context(), s.provider(), refresh)

			require.ErrorIs(t, err, connectors.ErrSignInAgain)
		})
	}
}

// A device code or a refresh token goes to the provider's endpoint and
// is not carried on by a redirect to another.
func TestRefresh_FollowsNoRedirect(t *testing.T) {
	var reached bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	t.Cleanup(elsewhere.Close)
	s := serve(t, granted)
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/token", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirecting.Close)
	p := s.provider()
	p.TokenURL = redirecting.URL + "/login/oauth/access_token"

	_, err := newClock().client(s).Refresh(t.Context(), p, refresh)

	require.ErrorIs(t, err, connectors.ErrSignInFailed)
	assert.False(t, reached)
	assert.NotContains(t, err.Error(), refresh)

	// The control: the same refresh at the provider's own endpoint.
	_, err = newClock().client(s).Refresh(t.Context(), s.provider(), refresh)
	require.NoError(t, err)
}
