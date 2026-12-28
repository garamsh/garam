package session

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// callbackPath is the loopback redirect URI's path.
const callbackPath = "/callback"

// signInWait is how long the loopback listener waits for the browser
// to come back before it closes.
const signInWait = 10 * time.Minute

// idTokenLeeway is the clock skew an ID token's times are read with.
const idTokenLeeway = time.Minute

// Authorization is a sign-in by the authorization code with PKCE
// (ADR-0340) in progress: the page the person opens in the system
// browser, and the listener on 127.0.0.1 the browser comes back to.
// The listener takes one answer of this sign-in's state, or closes
// when the wait lapses or Close is called.
type Authorization struct {
	// URL is the authorization request, opened in the system browser.
	URL string

	issuer   *platformsdk.IssuerConfiguration
	redirect string
	state    string
	nonce    string
	verifier string
	key      *ecdsa.PrivateKey
	keyDER   []byte

	listener net.Listener
	answer   chan callback
	once     sync.Once
	closed   chan struct{}
}

// callback is what the browser brought back: a code, or why there is
// none.
type callback struct {
	code string
	err  error
}

// Authorize discovers the issuer at the endpoint, opens a listener on
// a port of 127.0.0.1 the system picks (RFC 8252 §7.3), and answers the
// authorization request of App.Client redirecting there.
func (s *Session) Authorize(ctx context.Context) (*Authorization, error) {
	return s.authorize(ctx, "")
}

// AuthorizeAgain is Authorize that has the person sign in at the issuer
// also where the browser is signed in already (OpenID Connect Core
// §3.1.2.1, prompt=login), for what asks for a recent sign-in.
func (s *Session) AuthorizeAgain(ctx context.Context) (*Authorization, error) {
	return s.authorize(ctx, "login")
}

func (s *Session) authorize(ctx context.Context, prompt string) (*Authorization, error) {
	if s.App.Client == "" {
		return nil, errorx.New(errorx.KindFailedPrecondition, "the app is not a registered client of the issuer")
	}
	issuer, err := s.discover(ctx)
	if err != nil {
		return nil, err
	}
	verifier, err := randomToken()
	if err != nil {
		return nil, err
	}
	state, err := randomToken()
	if err != nil {
		return nil, err
	}
	nonce, err := randomToken()
	if err != nil {
		return nil, err
	}
	key, keyDER, err := newDeviceKey()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, errorx.Wrap(err, "loopback listener", errorx.KindUnavailable)
	}
	a := &Authorization{
		issuer:   issuer,
		redirect: "http://" + listener.Addr().String() + callbackPath,
		state:    state,
		nonce:    nonce,
		verifier: verifier,
		key:      key,
		keyDER:   keyDER,
		listener: listener,
		answer:   make(chan callback, 1),
		closed:   make(chan struct{}),
	}
	sum := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {s.App.Client},
		"redirect_uri":          {a.redirect},
		"scope":                 {"openid profile"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	if prompt != "" {
		query.Set("prompt", prompt)
	}
	a.URL = issuer.AuthorizationEndpoint + "?" + query.Encode()
	server := &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	go func() {
		wait := s.SignInWait
		if wait == 0 {
			wait = signInWait
		}
		select {
		case <-time.After(wait):
		case <-a.closed:
		}
		a.Close()
		// The answer that closed it is still being written.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	return a, nil
}

// Close stops listening; a sign-in not yet finished ends.
func (a *Authorization) Close() {
	a.once.Do(func() {
		close(a.closed)
		_ = a.listener.Close()
	})
}

// ServeHTTP takes the browser's return. Another path, or a state not
// this sign-in's, is refused and the listener waits on; the first
// return of this state is the answer, after which it listens no more.
func (a *Authorization) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Path != callbackPath {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	if len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(a.state)) != 1 {
		http.Error(w, "This sign-in was not started by garam on this computer.", http.StatusBadRequest)
		return
	}
	var answer callback
	switch {
	case len(q["iss"]) != 1 || q.Get("iss") != a.issuer.Issuer:
		answer.err = errorx.New(errorx.KindPermissionDenied, "the sign-in came back from another issuer than garam's")
	case q.Get("error") != "":
		answer.err = errorx.New(errorx.KindPermissionDenied, "the issuer refused the sign-in: "+q.Get("error"))
	case len(q["code"]) != 1 || q.Get("code") == "":
		answer.err = errorx.New(errorx.KindInvalidArgument, "the sign-in came back without a code")
	default:
		answer.code = q.Get("code")
	}
	select {
	case a.answer <- answer:
	default:
		http.Error(w, "This sign-in has already finished.", http.StatusConflict)
		return
	}
	a.Close()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if answer.err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintln(w, "garam could not sign in. Go back to the app to try again.")
		return
	}
	_, _ = fmt.Fprintln(w, "You are signed in to garam. You can close this tab and go back to the app.")
}

// Complete waits for the browser to come back to a, redeems its code
// with the verifier, checks the ID token, and keeps the session. It
// ends when a lapses or is closed, or ctx ends.
func (s *Session) Complete(ctx context.Context, a *Authorization) error {
	return s.complete(ctx, a, nil)
}

// ErrOtherPerson is a sign-in by another person than the one it was for.
var ErrOtherPerson = errorx.NewWithCode(errorx.KindFailedPrecondition, "session.other_person",
	"another account signed in than the one that is signed in here", nil)

// CompleteAs is Complete for the person alone, whose GRN the issuer
// names them by. Another's sign-in is ErrOtherPerson and changes
// nothing. Theirs takes the place of the session there was, which ends.
func (s *Session) CompleteAs(ctx context.Context, a *Authorization, person string) error {
	return s.complete(ctx, a, func(subject string) error {
		if subject != person {
			return ErrOtherPerson
		}
		// One that cannot be ended now lapses at the issuer on its own.
		_, _ = s.Logout(ctx)
		return nil
	})
}

// complete is Complete that asks may, where there is one, once it is
// known who signed in and before anything is kept.
func (s *Session) complete(ctx context.Context, a *Authorization, may func(subject string) error) error {
	defer a.Close()
	var answer callback
	select {
	case answer = <-a.answer:
	case <-a.closed:
		select {
		case answer = <-a.answer:
		default:
			return errorx.New(errorx.KindDeadlineExceeded, "the sign-in was not finished in the browser; "+s.App.SignIn+" again")
		}
	case <-ctx.Done():
		return errorx.Wrap(ctx.Err(), "waiting for the browser", errorx.KindCanceled)
	}
	if answer.err != nil {
		return answer.err
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {s.App.Client},
		"code":          {answer.code},
		"redirect_uri":  {a.redirect},
		"code_verifier": {a.verifier},
	}
	if name := s.deviceName(); name != "" {
		form.Set("device_name", name)
	}
	tokens, err := s.requestTokens(ctx, a.issuer, form, a.key)
	if err != nil {
		return err
	}
	if tokens.IdToken == nil || tokens.RefreshToken == nil {
		return errorx.New(errorx.KindUnavailable, "the issuer answered the code without an ID token or a refresh token")
	}
	subject, err := s.verifyIDToken(ctx, a.issuer, *tokens.IdToken, a.nonce)
	if err != nil {
		return err
	}
	if may != nil {
		if err := may(subject); err != nil {
			return err
		}
	}
	now := s.Now()
	// A person signing in may be another than the one signed in before.
	s.bots.reset()
	return s.Store.Update(func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		if e == nil {
			e = &Entry{}
			f.Endpoints[s.Endpoint] = e
		}
		keepClient(e, tokens, now)
		e.DeviceKey = DeviceKey(a.keyDER)
		e.Person = subject
		return true, nil
	})
}

// discover reads the issuer's discovery document under the endpoint.
// Its issuer is the endpoint's /api, as the URL it was read from says
// (OpenID Connect Discovery §4.3), and its endpoints are https, or http
// on a loopback address, since tokens cross them.
func (s *Session) discover(ctx context.Context) (*platformsdk.IssuerConfiguration, error) {
	client, err := s.Anonymous()
	if err != nil {
		return nil, err
	}
	resp, err := client.GetIssuerConfigurationWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "issuer discovery", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, unexpected(resp.HTTPResponse)
	}
	issuer := resp.JSON200
	if issuer.Issuer != s.APIBase() {
		return nil, errorx.New(errorx.KindFailedPrecondition,
			fmt.Sprintf("the issuer at %s names itself %q", s.APIBase(), issuer.Issuer))
	}
	if !slices.Contains(issuer.CodeChallengeMethodsSupported, "S256") {
		return nil, errorx.New(errorx.KindFailedPrecondition, "the issuer does not take PKCE's S256")
	}
	for _, endpoint := range []string{issuer.AuthorizationEndpoint, issuer.TokenEndpoint, issuer.JwksUri} {
		if !carriesTokens(endpoint) {
			return nil, errorx.New(errorx.KindFailedPrecondition,
				fmt.Sprintf("the issuer names %q, which is not https", endpoint))
		}
	}
	return issuer, nil
}

// carriesTokens reports whether raw is an absolute URL tokens may cross:
// https, or http to a loopback address.
func carriesTokens(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && loopback(u.Hostname()))
}

// ErrProofRefused is the issuer refusing two proofs in a row: the
// PC's clock is more than a minute off, or the client is one the issuer
// takes no proof of.
var ErrProofRefused = errorx.NewWithCode(errorx.KindInvalidArgument, "session.proof_refused",
	"the token endpoint refused this device's proof: invalid_dpop_proof; check the clock and update the app", nil)

// requestTokens posts form to the issuer's token endpoint, proved by
// the session's device key (RFC 9449). A refused
// refresh token is the session ended; any other refusal is reported.
func (s *Session) requestTokens(ctx context.Context, issuer *platformsdk.IssuerConfiguration, form url.Values, key *ecdsa.PrivateKey) (*platformsdk.ClientTokenResponse, error) {
	resp, err := s.post(ctx, issuer.TokenEndpoint, form, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		var tokens platformsdk.ClientTokenResponse
		if err := json.NewDecoder(resp.Body).Decode(&tokens); err != nil || tokens.AccessToken == "" {
			return nil, errorx.New(errorx.KindUnavailable, "the token endpoint answered no token")
		}
		return &tokens, nil
	case http.StatusBadRequest:
		var refusal platformsdk.OAuthError
		if err := json.NewDecoder(resp.Body).Decode(&refusal); err != nil {
			return nil, unexpected(resp)
		}
		if refusal.Error == platformsdk.InvalidGrant && form.Get("grant_type") == "refresh_token" {
			return nil, s.notSignedIn()
		}
		if string(refusal.Error) == invalidProof {
			return nil, ErrProofRefused
		}
		return nil, errorx.New(errorx.KindInvalidArgument, "the token endpoint refused the request: "+string(refusal.Error))
	default:
		return nil, unexpected(resp)
	}
}

// verifyIDToken checks raw is an RS256 JWT a key of the issuer's set
// signed, of the issuer, for App.Client, live now, and carrying nonce,
// and answers whom it is of.
func (s *Session) verifyIDToken(ctx context.Context, issuer *platformsdk.IssuerConfiguration, raw, nonce string) (string, error) {
	refused := func(why string) (string, error) {
		return "", errorx.New(errorx.KindPermissionDenied, "the issuer's ID token "+why)
	}
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || len(token.Headers) != 1 {
		return refused("is not an RS256 JWT")
	}
	keys, err := s.issuerKeys(ctx, issuer)
	if err != nil {
		return "", err
	}
	matching := keys.Key(token.Headers[0].KeyID)
	if len(matching) != 1 {
		return refused("names a key the issuer does not publish")
	}
	var claims jwt.Claims
	var extra struct {
		Nonce string `json:"nonce"`
	}
	if err := token.Claims(matching[0].Key, &claims, &extra); err != nil {
		return refused("is not signed by the issuer's key")
	}
	err = claims.ValidateWithLeeway(jwt.Expected{
		Issuer: issuer.Issuer, AnyAudience: jwt.Audience{s.App.Client}, Time: s.Now(),
	}, idTokenLeeway)
	if err != nil {
		return refused("does not hold for this app now: " + err.Error())
	}
	if subtle.ConstantTimeCompare([]byte(extra.Nonce), []byte(nonce)) != 1 {
		return refused("carries another sign-in's nonce")
	}
	return claims.Subject, nil
}

// issuerKeys reads the key set the discovery document names.
func (s *Session) issuerKeys(ctx context.Context, issuer *platformsdk.IssuerConfiguration) (*jose.JSONWebKeySet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer.JwksUri, nil)
	if err != nil {
		return nil, errorx.Wrap(err, "issuer keys")
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, errorx.Wrap(err, "issuer keys", errorx.KindUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, unexpected(resp)
	}
	var keys jose.JSONWebKeySet
	if err := json.NewDecoder(resp.Body).Decode(&keys); err != nil {
		return nil, errorx.Wrap(err, "issuer keys", errorx.KindUnavailable)
	}
	return &keys, nil
}

// refreshClient spends a client's refresh token at the issuer's token
// endpoint for the next pair.
func (s *Session) refreshClient(ctx context.Context, refresh string, key *ecdsa.PrivateKey) (*platformsdk.ClientTokenResponse, error) {
	issuer, err := s.discover(ctx)
	if err != nil {
		return nil, err
	}
	tokens, err := s.requestTokens(ctx, issuer, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {s.App.Client}, "refresh_token": {refresh},
	}, key)
	if err != nil {
		return nil, err
	}
	if tokens.RefreshToken == nil {
		return nil, errorx.New(errorx.KindUnavailable, "the issuer answered the refresh without the next refresh token")
	}
	return tokens, nil
}

// keepClient writes tokens the issuer answered into e as answered at
// now. The issuer names no refresh token lifetime, so the entry holds
// none and the session lasts until a refresh is refused.
func keepClient(e *Entry, t *platformsdk.ClientTokenResponse, now time.Time) {
	e.AccessToken, e.AccessExpiresAt = t.AccessToken, now.Add(time.Duration(t.ExpiresIn)*time.Second)
	e.RefreshToken, e.RefreshExpiresAt, e.Ended = *t.RefreshToken, time.Time{}, false
}

// randomToken is 32 random bytes, base64url: a PKCE verifier of RFC
// 7636 §4.1's form, and a state or nonce no one guesses.
func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", errorx.Wrap(err, "random")
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
