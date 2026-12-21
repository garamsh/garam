package machinetoken

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// tokenExchangeGrant, accessTokenType and jwtTokenType are RFC 8693's names for the delegation exchange
	// of garam-server ADR-0362.
	tokenExchangeGrant = "urn:ietf:params:oauth:grant-type:token-exchange"
	accessTokenType    = "urn:ietf:params:oauth:token-type:access_token"
	jwtTokenType       = "urn:ietf:params:oauth:token-type:jwt"
)

// DelegationConfig is what a Delegation exchanges with.
type DelegationConfig struct {
	// Endpoint is the URL the exchange is sent to: garam's /oauth/token on the listener this process dials.
	Endpoint string
	// Identity is the instance the bot assertion is signed as.
	Identity Identity
	// Token answers the instance's own access token, the exchange's subject, and Invalidate drops one a
	// protected call refused, so the next Token exchanges again.
	Token      func(ctx context.Context) (string, error)
	Invalidate func(token string)
	// Workload proves the cluster's workload at each exchange.
	Workload WorkloadProof
	// HTTP verifies garam's server certificate.
	HTTP *http.Client
	// Now and Random default to the clock and crypto/rand.
	Now    func() time.Time
	Random io.Reader
}

// Delegation is the connector's exchange for a bot's token (garam-server ADR-0362): the instance's access
// token is the subject, an assertion the instance signs for the bot is the actor, and the workload proof
// authenticates the cluster.
type Delegation struct {
	cfg DelegationConfig
}

// NewDelegation returns a Delegation exchanging under cfg.
func NewDelegation(cfg DelegationConfig) *Delegation {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Random == nil {
		cfg.Random = rand.Reader
	}
	return &Delegation{cfg: cfg}
}

// Delegated is the token garam issued for one bot.
type Delegated struct {
	// AccessToken is the JWT, bound to the key the assertion carried.
	AccessToken string
	// TokenType is the token_type garam answered: DPoP for a bound token.
	TokenType string
	// ExpiresIn is the token's lifetime.
	ExpiresIn time.Duration
	// Owner is the JWT's sub: the GRN of the person the bot acts for.
	Owner string
}

// DelegationError is garam refusing or failing the exchange.
type DelegationError struct {
	// Status is the HTTP status, 0 where garam was not reached.
	Status int
	// Code is the OAuth error, empty where garam named none.
	Code        string
	Description string
	Err         error
}

func (e *DelegationError) Error() string {
	switch {
	case e.Err != nil:
		return fmt.Sprintf("exchange for a bot's token: %v", e.Err)
	case e.Code != "":
		return fmt.Sprintf("garam refused the bot's token exchange (%d %s): %s", e.Status, e.Code, e.Description)
	}
	return fmt.Sprintf("garam answered the bot's token exchange %d", e.Status)
}

func (e *DelegationError) Unwrap() error { return e.Err }

// Refused reports whether garam decided the refusal itself, a 4xx other than a rejected instance token or
// a throttle, so the same request would be refused again.
func (e *DelegationError) Refused() bool {
	return e.Err == nil && e.Status >= 400 && e.Status < 500 && e.Status != http.StatusUnauthorized && e.Status != http.StatusTooManyRequests
}

// botAssertionClaims are the claims beside the registered ones: the key the bot's token is bound to.
type botAssertionClaims struct {
	Confirmation struct {
		JWK any `json:"jwk"`
	} `json:"cnf"`
}

// Exchange asks garam for a token of bot, bound to jwk, for audience and scope. A 401 is a rejected
// instance token and is retried once with a new one.
func (d *Delegation) Exchange(ctx context.Context, bot string, jwk any, audience string, scope []string) (Delegated, error) {
	delegated, err := d.once(ctx, bot, jwk, audience, scope)
	var failed *DelegationError
	if errors.As(err, &failed) && failed.Status == http.StatusUnauthorized {
		if token, held := d.cfg.Token(ctx); held == nil {
			d.cfg.Invalidate(token)
		}
		return d.once(ctx, bot, jwk, audience, scope)
	}
	return delegated, err
}

func (d *Delegation) once(ctx context.Context, bot string, jwk any, audience string, scope []string) (Delegated, error) {
	subject, err := d.cfg.Token(ctx)
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	id, err := d.cfg.Identity.Signer()
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	var claims botAssertionClaims
	claims.Confirmation.JWK = jwk
	assertion, err := signAs(id, bot, claims, d.cfg.Now(), d.cfg.Random)
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	proof, err := d.cfg.Workload.Proof(ctx)
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	form := url.Values{
		"grant_type":            {tokenExchangeGrant},
		"subject_token":         {subject},
		"subject_token_type":    {accessTokenType},
		"actor_token":           {assertion},
		"actor_token_type":      {jwtTokenType},
		"client_assertion_type": {proof.Type},
		"client_assertion":      {proof.Token},
		"audience":              {audience},
		"scope":                 {strings.Join(scope, " ")},
		"requested_token_type":  {jwtTokenType},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.cfg.Endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Delegated{}, &DelegationError{Err: fmt.Errorf("build the exchange: %w", err)}
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := d.cfg.HTTP.Do(request)
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	if err != nil {
		return Delegated{}, &DelegationError{Err: fmt.Errorf("read the exchange's answer: %w", err)}
	}
	if response.StatusCode != http.StatusOK {
		var refused oauthError
		_ = json.Unmarshal(body, &refused)
		return Delegated{}, &DelegationError{Status: response.StatusCode, Code: refused.Error, Description: refused.Description}
	}
	var answered oauthToken
	if err := json.Unmarshal(body, &answered); err != nil || answered.AccessToken == "" || answered.ExpiresIn <= 0 {
		return Delegated{}, &DelegationError{Err: errors.New("garam's answer to the exchange carries no token or no lifetime")}
	}
	owner, err := subjectOf(answered.AccessToken)
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	return Delegated{
		AccessToken: answered.AccessToken,
		TokenType:   answered.TokenType,
		ExpiresIn:   time.Duration(answered.ExpiresIn) * time.Second,
		Owner:       owner,
	}, nil
}

// subjectOf reads the sub of a JWT without verifying it: garam issued it over the connection this process
// verified, and the sub only names the owner in the user-agent comment.
func subjectOf(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("garam's token is not a JWT")
	}
	payload, err := base64URL(parts[1])
	if err != nil {
		return "", errors.New("garam's token is not a JWT")
	}
	var claims struct {
		Subject string `json:"sub"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Subject == "" {
		return "", errors.New("garam's token names no owner")
	}
	return claims.Subject, nil
}

func base64URL(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
