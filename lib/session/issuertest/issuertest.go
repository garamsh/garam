// Package issuertest is a stand-in for garam's OIDC issuer (ADR-0340)
// for tests of a native client: its discovery document, its key set,
// an authorization endpoint that signs the person in at once, and the
// token endpoint's authorization_code and refresh_token grants. It
// answers under /api of whatever origin serves it, as garam's issuer
// does.
package issuertest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Client is the native client the issuer registers.
const Client = "desktop"

// Subject is the person every code signs in.
const Subject = "grn:user/ada"

// Issuer is the stand-in. Its zero value is not usable; New makes one.
type Issuer struct {
	// IDClaims, where set, alters an ID token's claims before it is
	// signed, so a test can answer a token the client must refuse.
	IDClaims func(claims map[string]any)
	// SignWith, where set, signs ID tokens with a key the set does not
	// publish, under the published key's id.
	SignWith *rsa.PrivateKey

	// Now, where set, is the time a proof's iat is read against, for a
	// test whose client runs on a clock of its own.
	Now func() time.Time

	key *rsa.PrivateKey

	mu      sync.Mutex
	codes   map[string]grant
	refresh map[string]string
	spent   map[string]bool
	issued  int
	coded   int
	nonce   string
	// Refreshes counts the refresh grants answered.
	Refreshes int
	// Proofs are the DPoP proofs the token endpoint accepted, in
	// order.
	Proofs []Proof
	// DeviceNames are the device_name values the code redemptions
	// carried.
	DeviceNames []string
	// Exchanged, where set, alters the claims of a delegated token and
	// the answer around it before they are sent, so a test can answer
	// what the client must refuse.
	Exchanged func(claims map[string]any, answer map[string]any)
	// Refuses, where set, names the bots whose exchange is refused, as
	// garam refuses a bot that is switched off or revoked.
	Refuses func(bot string) bool
	// RefusesScope, where set, says which scopes are refused, as garam
	// refuses an action it does not know: as an invalid_request.
	RefusesScope func(scope []string) bool
	// Over, where set, says which runs of a bot are over, as garam
	// refuses an exchange that names one.
	Over func(run string) bool
	// Exchanges are the bot assertions the token endpoint accepted, in
	// order.
	Exchanges []Exchange
	// AlwaysRefuseNonce makes the issuer answer use_dpop_nonce to every
	// proof, whatever nonce it names.
	AlwaysRefuseNonce bool
	// NonceRefusals counts the use_dpop_nonce answers given.
	NonceRefusals int
}

// Proof is what an accepted DPoP proof said.
type Proof struct {
	Type, Alg, Method, URL, Nonce, JTI string
	IssuedAt                           int64
	// JWK is the public key the proof carried, and Thumbprint its
	// RFC 7638 thumbprint, which the issuer binds a session to.
	JWK        jose.JSONWebKey
	Thumbprint string
}

// grant is what a code was issued for.
type grant struct {
	redirect, challenge, nonce string
}

const exchangeGrant = "urn:ietf:params:oauth:grant-type:token-exchange"

// keyID is the published key's id.
const keyID = "issuertest"

// New is an issuer with a fresh signing key.
func New() *Issuer {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return &Issuer{key: key, codes: map[string]grant{}, refresh: map[string]string{}, spent: map[string]bool{},
		nonce: "nonce-0"}
}

// NonceNow is the nonce the issuer accepts.
func (i *Issuer) NonceNow() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.nonce
}

// RotateNonce makes the nonce the issuer accepts another, so the next
// proof naming the old one is answered use_dpop_nonce.
func (i *Issuer) RotateNonce() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.coded++
	i.nonce = "nonce-" + strconv.Itoa(i.coded+1000)
}

// Handles reports whether path, under /api, is one the issuer answers.
func Handles(path string) bool {
	path = strings.TrimPrefix(path, "/api")
	return path == "/.well-known/openid-configuration" || strings.HasPrefix(path, "/oauth/")
}

func (i *Issuer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	base := "http://" + r.Host + "/api"
	switch strings.TrimPrefix(r.URL.Path, "/api") {
	case "/.well-known/openid-configuration":
		send(w, http.StatusOK, map[string]any{
			"issuer": base, "authorization_endpoint": base + "/oauth/authorize",
			"token_endpoint": base + "/oauth/token", "jwks_uri": base + "/oauth/jwks",
			"userinfo_endpoint": base + "/oauth/userinfo", "response_types_supported": []string{"code"},
			"code_challenge_methods_supported": []string{"S256"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
			"authorization_response_iss_parameter_supported": true,
		})
	case "/v1/auth/logout":
		// A signed-in client's sign-out: the session ends.
		i.Revoke()
		w.WriteHeader(http.StatusNoContent)
	case "/oauth/jwks":
		send(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
			Key: &i.key.PublicKey, KeyID: keyID, Algorithm: "RS256", Use: "sig",
		}}})
	case "/oauth/authorize":
		i.authorize(w, r, base)
	case "/oauth/token":
		i.token(w, r, base)
	default:
		http.NotFound(w, r)
	}
}

// authorize redirects to the client with a code, as garam's issuer does
// for a browser signed in on the site.
func (i *Issuer) authorize(w http.ResponseWriter, r *http.Request, base string) {
	q := r.URL.Query()
	redirect, err := url.Parse(q.Get("redirect_uri"))
	if q.Get("client_id") != Client || err != nil || redirect.Scheme != "http" || redirect.Hostname() != "127.0.0.1" ||
		redirect.Path != "/callback" {
		http.Error(w, "unknown client or redirect URI", http.StatusBadRequest)
		return
	}
	back := redirect.Query()
	back.Set("iss", base)
	back.Set("state", q.Get("state"))
	if q.Get("code_challenge_method") != "S256" || len(q.Get("code_challenge")) != 43 {
		back.Set("error", "invalid_request")
	} else {
		i.mu.Lock()
		i.coded++
		code := "code-" + strconv.Itoa(i.coded)
		i.codes[code] = grant{redirect: q.Get("redirect_uri"), challenge: q.Get("code_challenge"), nonce: q.Get("nonce")}
		i.mu.Unlock()
		back.Set("code", code)
	}
	redirect.RawQuery = back.Encode()
	http.Redirect(w, r, redirect.String(), http.StatusFound)
}

func (i *Issuer) token(w http.ResponseWriter, r *http.Request, base string) {
	// An exchange names no client: its subject token says whose session it is.
	if err := r.ParseForm(); err != nil || (r.Form.Get("client_id") != Client && r.Form.Get("grant_type") != exchangeGrant) {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid_client"})
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	proved, ok := i.checkProof(w, r, base)
	if !ok {
		return
	}
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		g, ok := i.codes[r.Form.Get("code")]
		delete(i.codes, r.Form.Get("code"))
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !ok || g.redirect != r.Form.Get("redirect_uri") || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			send(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
			return
		}
		idToken, err := i.idToken(base, g.nonce)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		i.DeviceNames = append(i.DeviceNames, r.Form.Get("device_name"))
		answer := i.pair(proved.Thumbprint)
		answer["id_token"] = idToken
		send(w, http.StatusOK, answer)
	case exchangeGrant:
		i.exchange(w, r, base, proved)
	case "refresh_token":
		bound, live := i.refresh[r.Form.Get("refresh_token")]
		if !live || bound != proved.Thumbprint {
			// A refresh token another key's proof presents is not spent.
			send(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
			return
		}
		delete(i.refresh, r.Form.Get("refresh_token"))
		i.Refreshes++
		send(w, http.StatusOK, i.pair(bound))
	default:
		send(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
	}
}

// Exchange is what an accepted exchange for a bot carried.
type Exchange struct {
	// Errand is the errand the token is for, empty for any other.
	Errand string
	// Run is the assertion's bot_run, empty where it names none.
	Run           string
	Bot, Audience string
	Scope         []string
	// Bound is the thumbprint of the assertion's cnf.jwk.
	Bound string
	// JWK is the assertion's cnf.jwk as it was sent.
	JWK json.RawMessage
}

// exchange answers a desktop's exchange for a bot as garam-server's
// does: the subject token is a live session's access token, the
// assertion is signed by the key the session is bound to, is not older
// than a minute, names the token endpoint and a jti not seen, and
// carries a public P-256 key, and a delegated token bound to that key
// is answered; i.mu is held.
func (i *Issuer) exchange(w http.ResponseWriter, r *http.Request, base string, proved Proof) {
	refuse := func() { send(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"}) }
	scope := strings.Fields(r.Form.Get("scope"))
	if len(scope) == 0 || i.RefusesScope != nil && i.RefusesScope(scope) {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if !strings.HasPrefix(r.Form.Get("subject_token"), "access-") {
		refuse()
		return
	}
	token, err := jwt.ParseSigned(r.Form.Get("actor_token"), []jose.SignatureAlgorithm{jose.ES256})
	if err != nil || len(token.Headers) != 1 || token.Headers[0].JSONWebKey == nil {
		refuse()
		return
	}
	head := token.Headers[0]
	if typ, _ := head.ExtraHeaders[jose.HeaderType].(string); typ != "bot-assertion+jwt" {
		refuse()
		return
	}
	var claims struct {
		jwt.Claims
		Run string `json:"bot_run"`
		CNF struct {
			JWK jose.JSONWebKey `json:"jwk"`
		} `json:"cnf"`
	}
	var raw struct {
		CNF struct {
			JWK json.RawMessage `json:"jwk"`
		} `json:"cnf"`
	}
	var sent json.RawMessage
	if token.Claims(head.JSONWebKey.Key, &claims) != nil || token.Claims(head.JSONWebKey.Key, &raw) != nil {
		refuse()
		return
	}
	sent = raw.CNF.JWK
	signer, err := head.JSONWebKey.Thumbprint(crypto.SHA256)
	bound, err2 := claims.CNF.JWK.Thumbprint(crypto.SHA256)
	if err != nil || err2 != nil || base64.RawURLEncoding.EncodeToString(signer) != proved.Thumbprint ||
		!claims.CNF.JWK.IsPublic() || claims.ID == "" || i.spent["assertion:"+claims.ID] ||
		len(claims.Audience) != 1 || claims.Audience[0] != base+"/oauth/token" || claims.Subject == "" ||
		claims.Expiry == nil || claims.IssuedAt == nil || claims.Expiry.Time().Sub(claims.IssuedAt.Time()) > time.Minute ||
		i.now().Sub(claims.IssuedAt.Time()).Abs() > time.Minute {
		refuse()
		return
	}
	if i.Refuses != nil && i.Refuses(claims.Subject) {
		refuse()
		return
	}
	if i.Over != nil && claims.Run != "" && i.Over(claims.Run) {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "reason": "bot.run_over"})
		return
	}
	i.spent["assertion:"+claims.ID] = true
	jkt := base64.RawURLEncoding.EncodeToString(bound)
	i.Exchanges = append(i.Exchanges, Exchange{Bot: claims.Subject, Audience: r.Form.Get("audience"),
		Scope: scope, Bound: jkt, JWK: sent, Errand: r.Form.Get("errand"), Run: claims.Run})
	now := time.Now()
	delegated := map[string]any{"iss": base, "sub": Subject, "act": map[string]any{"sub": claims.Subject},
		"aud": r.Form.Get("audience"), "scope": r.Form.Get("scope"), "client_id": Client, "cnf": map[string]any{"jkt": jkt},
		"iat": now.Unix(), "exp": now.Add(10 * time.Minute).Unix(), "jti": "d-" + strconv.Itoa(len(i.Exchanges)), "sid": "s1"}
	answer := map[string]any{"token_type": "DPoP", "expires_in": 600, "issued_token_type": "urn:ietf:params:oauth:token-type:access_token"}
	if i.Exchanged != nil {
		i.Exchanged(delegated, answer)
	}
	signingKey := i.key
	if i.SignWith != nil {
		signingKey = i.SignWith
	}
	sig, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: signingKey},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", keyID))
	if err == nil {
		answer["access_token"], err = jwt.Signed(sig).Claims(delegated).Serialize()
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	send(w, http.StatusOK, answer)
}

// pair issues the next access and refresh tokens, the refresh token
// bound to the key of thumbprint; i.mu is held.
func (i *Issuer) pair(thumbprint string) map[string]any {
	i.issued++
	n := strconv.Itoa(i.issued)
	i.refresh["refresh-"+n] = thumbprint
	return map[string]any{"access_token": "access-" + n, "token_type": "Bearer", "expires_in": 3600,
		"refresh_token": "refresh-" + n, "scope": "openid profile"}
}

// Revoke ends every session the issuer opened, so the next refresh is
// refused.
func (i *Issuer) Revoke() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.refresh = map[string]string{}
}

// idToken signs an ID token for the client, altered by IDClaims.
func (i *Issuer) idToken(base, nonce string) (string, error) {
	now := time.Now()
	claims := map[string]any{"iss": base, "sub": Subject, "aud": Client, "iat": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(), "auth_time": now.Unix(), "sid": "s1", "nonce": nonce}
	if i.IDClaims != nil {
		i.IDClaims(claims)
	}
	key := i.key
	if i.SignWith != nil {
		key = i.SignWith
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", keyID))
	if err != nil {
		return "", err
	}
	return jwt.Signed(signer).Claims(claims).Serialize()
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Approve is the person's browser: it opens url, the authorization
// request, and follows the issuer's redirect back to the app's
// listener, answering the status the listener gave.
func Approve(client *http.Client, url string) (int, error) {
	resp, err := client.Get(url)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// checkProof reads the request's DPoP proof (RFC 9449 §4.3) as garam's
// issuer does: one proof, ES256, its own jwk, this request's method and
// URL, made within a minute, never seen before, and naming the current
// nonce. It answers the refusal itself where the proof fails, and the
// accepted proof where it holds; i.mu is held.
func (i *Issuer) checkProof(w http.ResponseWriter, r *http.Request, base string) (Proof, bool) {
	refuse := func(code string) (Proof, bool) {
		send(w, http.StatusBadRequest, map[string]string{"error": code})
		return Proof{}, false
	}
	raw := r.Header.Values("DPoP")
	if len(raw) != 1 {
		return refuse("invalid_dpop_proof")
	}
	token, err := jwt.ParseSigned(raw[0], []jose.SignatureAlgorithm{jose.ES256})
	if err != nil || len(token.Headers) != 1 || token.Headers[0].JSONWebKey == nil ||
		!token.Headers[0].JSONWebKey.Valid() || !token.Headers[0].JSONWebKey.IsPublic() {
		return refuse("invalid_dpop_proof")
	}
	head := token.Headers[0]
	var claims struct {
		JTI   string `json:"jti"`
		HTM   string `json:"htm"`
		HTU   string `json:"htu"`
		IAT   int64  `json:"iat"`
		Nonce string `json:"nonce"`
	}
	typ, _ := head.ExtraHeaders[jose.HeaderType].(string)
	if typ != "dpop+jwt" || token.Claims(head.JSONWebKey.Key, &claims) != nil || claims.JTI == "" ||
		claims.HTM != r.Method || claims.HTU != base+"/oauth/token" ||
		i.now().Sub(time.Unix(claims.IAT, 0)).Abs() > time.Minute || i.spent[claims.JTI] {
		return refuse("invalid_dpop_proof")
	}
	if claims.Nonce != i.nonce || i.AlwaysRefuseNonce {
		i.NonceRefusals++
		w.Header().Set("DPoP-Nonce", i.nonce)
		return refuse("use_dpop_nonce")
	}
	jkt, err := head.JSONWebKey.Thumbprint(crypto.SHA256)
	if err != nil {
		return refuse("invalid_dpop_proof")
	}
	i.spent[claims.JTI] = true
	proved := Proof{Type: typ, Alg: head.Algorithm, Method: claims.HTM, URL: claims.HTU, Nonce: claims.Nonce,
		JTI: claims.JTI, IssuedAt: claims.IAT, JWK: *head.JSONWebKey, Thumbprint: base64.RawURLEncoding.EncodeToString(jkt)}
	i.Proofs = append(i.Proofs, proved)
	w.Header().Set("DPoP-Nonce", i.nonce)
	return proved, true
}

// now is the time proofs are read against.
func (i *Issuer) now() time.Time {
	if i.Now != nil {
		return i.Now()
	}
	return time.Now()
}
