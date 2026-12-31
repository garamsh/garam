package machinetoken

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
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
	// Log is told once of each bot garam refuses for naming no run.
	Log *slog.Logger
	// Now and Random default to the clock and crypto/rand.
	Now    func() time.Time
	Random io.Reader
}

// Delegation is the connector's exchange for a bot's token (garam-server ADR-0362): the instance's access
// token is the subject, an assertion the instance signs for the bot is the actor, and the workload proof
// authenticates the cluster.
type Delegation struct {
	cfg DelegationConfig
	// noRun holds the bots the log was told garam refused for naming no run.
	noRun sync.Map
}

// NewDelegation returns a Delegation exchanging under cfg.
func NewDelegation(cfg DelegationConfig) *Delegation {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Random == nil {
		cfg.Random = rand.Reader
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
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

// The reasons garam refuses a run for: it has ended or is not the bot's, or the exchange names none where
// each must (garam ADR-0481 decision 18).
const (
	ReasonRunOver = "bot.run_over"
	ReasonNoRun   = "bot.no_run"
)

// DelegationError is garam refusing or failing the exchange.
type DelegationError struct {
	// Status is the HTTP status, 0 where garam was not reached.
	Status int
	// Code is the OAuth error, empty where garam named none.
	Code        string
	Description string
	// Reason says more of Code, empty where garam gave none: ReasonRunOver or ReasonNoRun of a run.
	Reason string
	// RetryAfter is the Retry-After header of the answer as garam sent it, empty where it sent none.
	RetryAfter string
	Err        error
}

func (e *DelegationError) Error() string {
	switch {
	case e.Err != nil:
		return fmt.Sprintf("exchange for a bot's token: %v", e.Err)
	case e.Code != "":
		code := e.Code
		if e.Reason == ReasonRunOver || e.Reason == ReasonNoRun {
			code += " " + e.Reason
		}
		return fmt.Sprintf("garam refused the bot's token exchange (%d %s): %s", e.Status, code, e.Description)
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
	Run string `json:"bot_run,omitempty"`
}

// Exchange asks garam for a token of bot in the run garam named run, empty where the token is of none
// (garam ADR-0481 decision 18), bound to jwk (whose RFC 7638 thumbprint is jkt), for audience and
// scope. It refuses an answer that is not what the exchange asks for: a token longer than 10 minutes, one that
// is not DPoP, one not bound to jkt, one whose actor is not the bot, or one of another run. A 401 other than invalid_client is a
// rejected instance token and is retried once with a new one.
func (d *Delegation) Exchange(ctx context.Context, bot, run string, jwk any, jkt, audience string, scope []string) (Delegated, error) {
	delegated, err := d.once(ctx, bot, run, jwk, jkt, audience, scope)
	var failed *DelegationError
	// invalid_client is the workload proof or the instance assertion refused, which a new instance token
	// does not mend.
	if errors.As(err, &failed) && failed.Status == http.StatusUnauthorized && failed.Code != "invalid_client" {
		if token, held := d.cfg.Token(ctx); held == nil {
			d.cfg.Invalidate(token)
		}
		delegated, err = d.once(ctx, bot, run, jwk, jkt, audience, scope)
	}
	if errors.As(err, &failed) && failed.Reason == ReasonNoRun {
		if _, told := d.noRun.LoadOrStore(bot, struct{}{}); !told {
			d.cfg.Log.Warn("garam refuses a bot's calls because they name no run. Unless the connector has just "+
				"started, its place issues it no tools, or its adapter cannot tell when a run's processes have ended",
				"bot", bot)
		}
	}
	return delegated, err
}

func (d *Delegation) once(ctx context.Context, bot, run string, jwk any, jkt, audience string, scope []string) (Delegated, error) {
	subject, err := d.cfg.Token(ctx)
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	id, err := d.cfg.Identity.Signer()
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	var claims botAssertionClaims
	claims.Confirmation.JWK, claims.Run = jwk, run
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
		return Delegated{}, &DelegationError{
			Status: response.StatusCode, Code: refused.Error, Description: refused.Description, Reason: refused.Reason,
			RetryAfter: response.Header.Get("Retry-After"),
		}
	}
	var answered oauthToken
	if err := json.Unmarshal(body, &answered); err != nil || answered.AccessToken == "" || answered.ExpiresIn <= 0 {
		return Delegated{}, &DelegationError{Err: errors.New("garam's answer to the exchange carries no token or no lifetime")}
	}
	if answered.ExpiresIn > int64(maxDelegatedLifetime/time.Second) {
		return Delegated{}, &DelegationError{Err: fmt.Errorf("garam's token lives %ds, over the %s the exchange allows",
			answered.ExpiresIn, maxDelegatedLifetime)}
	}
	if !strings.EqualFold(answered.TokenType, "DPoP") {
		return Delegated{}, &DelegationError{Err: errors.New("garam's token is not a DPoP token")}
	}
	token, err := claimsOf(answered.AccessToken)
	if err != nil {
		return Delegated{}, &DelegationError{Err: err}
	}
	switch {
	case token.Subject == "":
		return Delegated{}, &DelegationError{Err: errors.New("garam's token names no owner")}
	case token.Confirmation.JKT != jkt:
		return Delegated{}, &DelegationError{Err: errors.New("garam's token is not bound to the key the request carried")}
	case token.Actor.Subject != bot:
		return Delegated{}, &DelegationError{Err: errors.New("garam's token does not act for the bot asked")}
	case token.Run != run:
		return Delegated{}, &DelegationError{Err: errors.New("garam's token is not of the run asked")}
	}
	owner := token.Subject
	return Delegated{
		AccessToken: answered.AccessToken,
		TokenType:   answered.TokenType,
		ExpiresIn:   time.Duration(answered.ExpiresIn) * time.Second,
		Owner:       owner,
	}, nil
}

// maxDelegatedLifetime is the longest a delegated token lives (garam-server ADR 0362).
const maxDelegatedLifetime = 10 * time.Minute

// delegatedClaims are the claims of garam's token the connector reads.
type delegatedClaims struct {
	Subject string `json:"sub"`
	Actor   struct {
		Subject string `json:"sub"`
	} `json:"act"`
	Confirmation struct {
		JKT string `json:"jkt"`
	} `json:"cnf"`
	Run string `json:"bot_run"`
}

// claimsOf reads the claims of a JWT without verifying its signature: garam issued it over the connection
// this process verified, and the connector checks only that it is the token it asked for.
func claimsOf(token string) (delegatedClaims, error) {
	var claims delegatedClaims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, errors.New("garam's token is not a JWT")
	}
	payload, err := base64URL(parts[1])
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return claims, errors.New("garam's token is not a JWT")
	}
	return claims, nil
}

func base64URL(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
