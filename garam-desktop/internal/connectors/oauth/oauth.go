// Package oauth signs the owner in to a connector's provider and
// refreshes its token (RFC 6749 §6), with a public client that holds no
// secret. A provider with a device flow is signed in to with it (RFC
// 8628, ADR-0222): the owner enters a code at the provider in their own
// browser while the hub asks for the token, and the hub listens on no
// network. A provider with none is signed in to with a code and PKCE
// (ADR-0483 decision 16), which the browser brings back to a listener on
// 127.0.0.1 that lives for that one sign-in. No error it answers holds a
// token, a code or a verifier.
package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

const (
	// DefaultTimeout bounds one request to the provider.
	DefaultTimeout = 30 * time.Second
	// maxAnswer bounds the bytes read of one answer.
	maxAnswer = 64 << 10
	// defaultInterval is the pace RFC 8628 §3.2 sets where the provider
	// names none.
	defaultInterval = 5 * time.Second
	// slowDown is what RFC 8628 §3.5 adds to the pace at a slow_down.
	slowDown = 5 * time.Second
	// deviceGrant is the grant type of asking for a sign-in's token.
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
)

// Client is the connectors.Authorizer over HTTP.
type Client struct {
	// HTTP carries the requests; each is bounded by Timeout.
	HTTP    *http.Client
	Timeout time.Duration
	// Now and Sleep are the clock the wait keeps its pace by.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
}

var _ connectors.Authorizer = Client{}

// New returns the Client over the system's clock, with the default
// timeout. It follows no redirect, so a device code or a refresh token
// goes to the provider's own endpoint and nowhere else.
func New() Client {
	return Client{
		HTTP: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		Timeout: DefaultTimeout, Now: time.Now, Sleep: sleep,
	}
}

// sleep waits d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// answer is what the provider's endpoints answer, as JSON.
type answer struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int64  `json:"expires_in"`
	Interval        int64  `json:"interval"`

	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`

	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// Start implements connectors.Authorizer.
func (c Client) Start(ctx context.Context, p connectors.Provider) (connectors.Device, error) {
	if p.DeviceURL == "" {
		return c.authorize(ctx, p)
	}
	form := url.Values{"client_id": {p.ClientID}}
	if len(p.Scopes) > 0 {
		form.Set("scope", strings.Join(p.Scopes, " "))
	}
	started := c.Now()
	a, err := c.post(ctx, p.DeviceURL, form)
	if err != nil {
		return connectors.Device{}, err
	}
	if a.Error != "" {
		return connectors.Device{}, refusal(a)
	}
	verification, err := url.Parse(a.VerificationURI)
	if a.DeviceCode == "" || a.UserCode == "" || a.ExpiresIn <= 0 ||
		err != nil || verification.Scheme != "https" || verification.Host == "" {
		return connectors.Device{}, fmt.Errorf("%w: its answer is no sign-in's codes", connectors.ErrSignInFailed)
	}
	interval := defaultInterval
	if a.Interval > 0 {
		interval = time.Duration(a.Interval) * time.Second
	}
	return connectors.Device{
		Code:            connectors.Token(a.DeviceCode),
		UserCode:        a.UserCode,
		VerificationURI: verification.String(),
		Interval:        interval,
		ExpiresAt:       started.Add(time.Duration(a.ExpiresIn) * time.Second),
	}, nil
}

// Wait implements connectors.Authorizer.
func (c Client) Wait(ctx context.Context, p connectors.Provider, d connectors.Device) (connectors.Tokens, error) {
	if d.Await != nil {
		return d.Await(ctx)
	}
	form := url.Values{
		"client_id":   {p.ClientID},
		"device_code": {string(d.Code)},
		"grant_type":  {deviceGrant},
	}
	interval := d.Interval
	for {
		if !c.Now().Add(interval).Before(d.ExpiresAt) {
			return connectors.Tokens{}, connectors.ErrSignInExpired
		}
		if err := c.Sleep(ctx, interval); err != nil {
			return connectors.Tokens{}, err
		}
		a, err := c.post(ctx, p.TokenURL, form)
		if err != nil {
			return connectors.Tokens{}, err
		}
		switch a.Error {
		case "":
			return tokens(a)
		case "authorization_pending":
		case "slow_down":
			interval += slowDown
			if a.Interval > 0 {
				interval = max(interval, time.Duration(a.Interval)*time.Second)
			}
		case "access_denied":
			return connectors.Tokens{}, connectors.ErrSignInRefused
		case "expired_token":
			return connectors.Tokens{}, connectors.ErrSignInExpired
		default:
			return connectors.Tokens{}, refusal(a, string(d.Code))
		}
	}
}

// Refresh implements connectors.Authorizer.
func (c Client) Refresh(ctx context.Context, p connectors.Provider, refresh connectors.Token) (connectors.Tokens, error) {
	form := url.Values{
		"client_id":     {p.ClientID},
		"grant_type":    {"refresh_token"},
		"refresh_token": {string(refresh)},
	}
	if p.DeviceURL == "" {
		form.Set("resource", p.ServerURL)
	}
	a, err := c.post(ctx, p.TokenURL, form)
	if err != nil {
		return connectors.Tokens{}, err
	}
	switch a.Error {
	case "":
		t, err := tokens(a)
		if p.DeviceURL == "" {
			t.Client = p.ClientID
		}
		return t, err
	// RFC 6749 §5.2 answers a refresh token no longer accepted
	// invalid_grant; GitHub answers bad_refresh_token.
	// A registered client the provider no longer knows answers
	// invalid_client, and only signing in again registers another.
	case "invalid_grant", "bad_refresh_token", "invalid_client":
		return connectors.Tokens{}, connectors.ErrSignInAgain
	default:
		return connectors.Tokens{}, refusal(a, string(refresh))
	}
}

// tokens answers the tokens of a, which holds no error.
func tokens(a answer) (connectors.Tokens, error) {
	if a.AccessToken == "" || (a.TokenType != "" && !strings.EqualFold(a.TokenType, "bearer")) {
		return connectors.Tokens{}, fmt.Errorf("%w: its answer is no bearer token", connectors.ErrSignInFailed)
	}
	return connectors.Tokens{
		Access:  connectors.Token(a.AccessToken),
		Refresh: connectors.Token(a.RefreshToken),
	}, nil
}

// refusal is an error the provider answered that the hub has no step
// for, said by its code and its description, with each of secrets taken
// out of them should the provider have echoed one.
func refusal(a answer, secrets ...string) error {
	said := a.Error
	if a.ErrorDescription != "" {
		said += " (" + a.ErrorDescription + ")"
	}
	for _, secret := range secrets {
		if secret != "" {
			said = strings.ReplaceAll(said, secret, "[redacted]")
		}
	}
	return fmt.Errorf("%w: %w: %s", connectors.ErrSignInFailed, connectors.ErrSignInRejected, said)
}

// post sends form to endpoint and reads its JSON answer. A provider
// may answer an OAuth error with 400 or, as GitHub does, with 200; both
// are read. Any other status is a failure.
func (c Client) post(parent context.Context, endpoint string, form url.Values) (answer, error) {
	ctx, cancel := context.WithTimeout(parent, c.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return answer{}, fmt.Errorf("%w: %v", connectors.ErrSignInFailed, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// A wait cancelled or past its codes' expiry ends as such.
		if parentErr := parent.Err(); parentErr != nil {
			return answer{}, parentErr
		}
		// A *url.Error names the endpoint and the cause, never the
		// form, so it holds no code.
		return answer{}, fmt.Errorf("%w: %v", connectors.ErrSignInFailed, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return answer{}, fmt.Errorf("%w: reading its answer: %v", connectors.ErrSignInFailed, err)
	}
	if len(body) > maxAnswer {
		return answer{}, fmt.Errorf("%w: its answer is too large", connectors.ErrSignInFailed)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusBadRequest &&
		resp.StatusCode != http.StatusUnauthorized {
		return answer{}, fmt.Errorf("%w: it answered %d", connectors.ErrSignInFailed, resp.StatusCode)
	}
	var a answer
	if err := json.Unmarshal(body, &a); err != nil {
		return answer{}, fmt.Errorf("%w: its answer is no JSON", connectors.ErrSignInFailed)
	}
	if resp.StatusCode != http.StatusOK && a.Error == "" {
		return answer{}, fmt.Errorf("%w: it answered %d", connectors.ErrSignInFailed, resp.StatusCode)
	}
	return a, nil
}
