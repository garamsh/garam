package session

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/garamsh/garam/lib/errorx"
)

// The names RFC 8693 gives the exchange and its token types, and the
// type of the assertion the session's key signs (garam-server ADR-0372).
const (
	tokenExchangeGrant = "urn:ietf:params:oauth:grant-type:token-exchange"
	accessTokenType    = "urn:ietf:params:oauth:token-type:access_token"
	jwtTokenType       = "urn:ietf:params:oauth:token-type:jwt"
	botAssertionType   = "bot-assertion+jwt"
	// assertionLifetime is exp - iat of a bot assertion; garam refuses
	// more than 60 seconds.
	assertionLifetime = 60 * time.Second
	maxAnswer         = 1 << 20
)

// BotToken is the answer to an exchange for a bot, as the token
// endpoint gave it. The caller checks what it holds against what it
// asked for.
type BotToken struct {
	AccessToken string
	// TokenType is the token_type garam answered: DPoP for a token
	// bound to the key of the assertion.
	TokenType string
	// ExpiresIn is how long the token lives.
	ExpiresIn time.Duration
}

// ExchangeRefusal is the token endpoint refusing an exchange.
type ExchangeRefusal struct {
	Status int
	// Code is the OAuth error, empty where the endpoint named none.
	Code string
	// Reason is garam's own word for the refusal, as bot.run_over or
	// bot.no_run, empty where the endpoint named none.
	Reason string
}

func (e *ExchangeRefusal) Error() string {
	said := e.Code
	if e.Reason != "" {
		said += ", " + e.Reason
	}
	return fmt.Sprintf("the token endpoint refused the exchange (%d %s)", e.Status, said)
}

// Kind implements errorx.Error: an endpoint that failed, or that was
// asked too much, may answer the same exchange later.
func (e *ExchangeRefusal) Kind() errorx.Kind {
	switch {
	case e.Status >= http.StatusInternalServerError:
		return errorx.KindUnavailable
	case e.Status == http.StatusTooManyRequests:
		return errorx.KindResourceExhausted
	}
	return errorx.KindUnknown
}

func (e *ExchangeRefusal) Unwrap() error { return nil }

var _ errorx.Error = (*ExchangeRefusal)(nil)

// ExchangeForBot exchanges the session's access token for a token of
// the bot named by bot, a GRN, for audience and scope, bound to
// proofJWK, a public P-256 key as a JSON Web Key (RFC 7517). The
// actor token is an assertion the session's device key signs with that
// key as its jwk header, and carries proofJWK as cnf.jwk
// (garam-server ADR-0372). run is the bot's run that the token acts in,
// which the assertion claims as bot_run (garam-server ADR-0475): the
// token opens nothing once the run is over. Empty names none. A session
// bound to no key is signed out.
func (s *Session) ExchangeForBot(
	ctx context.Context, bot, run string, proofJWK json.RawMessage, audience string, scope []string,
) (BotToken, error) {
	return s.exchangeForBot(ctx, actor{bot: bot, run: run}, proofJWK, audience, scope)
}

// actor is who a delegated token acts as: a bot, and the run of it, or
// the errand, the token is for. An errand is a personal bot's and has
// no run.
type actor struct {
	bot, run, errand string
}

// exchangeForBot is ExchangeForBot for one errand of the bot where as
// names one (garam-server ADR-0395): the token then opens that errand's
// task alone.
func (s *Session) exchangeForBot(
	ctx context.Context, as actor, proofJWK json.RawMessage, audience string, scope []string,
) (BotToken, error) {
	var public jose.JSONWebKey
	if err := public.UnmarshalJSON(proofJWK); err != nil || !public.IsPublic() {
		return BotToken{}, errorx.New(errorx.KindInvalidArgument, "the proof key is not a public JSON Web Key")
	}
	if key, ok := public.Key.(*ecdsa.PublicKey); !ok || key.Curve.Params().Name != "P-256" {
		return BotToken{}, errorx.New(errorx.KindInvalidArgument, "the proof key is not a P-256 key")
	}
	subject, err := s.Bearer(ctx)
	if err != nil {
		return BotToken{}, err
	}
	var key *ecdsa.PrivateKey
	err = s.Store.UpdateContext(ctx, func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		if !e.SignedIn(s.Now()) {
			return false, s.notSignedIn()
		}
		var err error
		key, err = s.deviceKeyOf(e)
		return false, err
	})
	if err != nil {
		return BotToken{}, err
	}
	issuer, err := s.discover(ctx)
	if err != nil {
		return BotToken{}, err
	}
	// The key is sent as it parsed, never as the caller wrote it: members
	// it does not use, and whatever else rides in the bytes, stay behind.
	bound, err := public.MarshalJSON()
	if err != nil {
		return BotToken{}, errorx.Wrap(err, "the proof key")
	}
	// The assertion lives a minute, so each send signs its own: one that
	// waited, as across the PC's sleep, is not sent again.
	resp, err := s.postMade(ctx, issuer.TokenEndpoint, func() (url.Values, error) {
		assertion, err := s.botAssertion(key, as, bound, issuer.TokenEndpoint)
		if err != nil {
			return nil, err
		}
		form := url.Values{
			"grant_type":           {tokenExchangeGrant},
			"subject_token":        {subject},
			"subject_token_type":   {accessTokenType},
			"actor_token":          {assertion},
			"actor_token_type":     {jwtTokenType},
			"requested_token_type": {jwtTokenType},
			"audience":             {audience},
			"scope":                {strings.Join(scope, " ")},
		}
		if as.errand != "" {
			form.Set("errand", as.errand)
		}
		return form, nil
	}, key)
	if err != nil {
		return BotToken{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	var answer struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
		Error       string `json:"error"`
		Reason      string `json:"reason"`
	}
	decoded := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer)
	if resp.StatusCode != http.StatusOK {
		return BotToken{}, &ExchangeRefusal{Status: resp.StatusCode, Code: answer.Error, Reason: answer.Reason}
	}
	if decoded != nil || answer.AccessToken == "" || answer.ExpiresIn <= 0 {
		return BotToken{}, errorx.New(errorx.KindUnavailable, "the token endpoint answered no token or no lifetime")
	}
	return BotToken{AccessToken: answer.AccessToken, TokenType: answer.TokenType,
		ExpiresIn: time.Duration(answer.ExpiresIn) * time.Second}, nil
}

// botAssertion is the bot assertion key signs: ES256, with key as the
// jwk header, claiming sub the bot, aud the token endpoint, a jti no
// other assertion shares, cnf.jwk the key the token is to be bound to,
// and bot_run where the token acts in a run.
func (s *Session) botAssertion(key *ecdsa.PrivateKey, as actor, proofJWK json.RawMessage, audience string) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{}).WithType(botAssertionType).WithHeader("jwk", jose.JSONWebKey{Key: &key.PublicKey}))
	if err != nil {
		return "", errorx.Wrap(err, "bot assertion")
	}
	id, err := randomToken()
	if err != nil {
		return "", err
	}
	issued := s.Now().Truncate(time.Second)
	claims := map[string]any{"cnf": map[string]any{"jwk": proofJWK}}
	if as.run != "" {
		claims["bot_run"] = as.run
	}
	signed, err := jwt.Signed(signer).Claims(jwt.Claims{
		Subject: as.bot, Audience: jwt.Audience{audience}, ID: id,
		IssuedAt: jwt.NewNumericDate(issued), Expiry: jwt.NewNumericDate(issued.Add(assertionLifetime)),
	}).Claims(claims).Serialize()
	if err != nil {
		return "", errorx.Wrap(err, "bot assertion")
	}
	return signed, nil
}
