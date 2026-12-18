// Package issuertest is a stand-in for garam's OIDC issuer (ADR-0340)
// for tests of a native client: its discovery document, its key set,
// an authorization endpoint that signs the person in at once, and the
// token endpoint's authorization_code and refresh_token grants. It
// answers under /api of whatever origin serves it, as garam's issuer
// does.
package issuertest

import (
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

	key *rsa.PrivateKey

	mu      sync.Mutex
	codes   map[string]grant
	refresh map[string]bool
	issued  int
	coded   int
	// Refreshes counts the refresh grants answered.
	Refreshes int
}

// grant is what a code was issued for.
type grant struct {
	redirect, challenge, nonce string
}

// keyID is the published key's id.
const keyID = "issuertest"

// New is an issuer with a fresh signing key.
func New() *Issuer {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return &Issuer{key: key, codes: map[string]grant{}, refresh: map[string]bool{}}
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
	if err := r.ParseForm(); err != nil || r.Form.Get("client_id") != Client {
		send(w, http.StatusBadRequest, map[string]string{"error": "invalid_client"})
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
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
		answer := i.pair()
		answer["id_token"] = idToken
		send(w, http.StatusOK, answer)
	case "refresh_token":
		if !i.refresh[r.Form.Get("refresh_token")] {
			send(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
			return
		}
		delete(i.refresh, r.Form.Get("refresh_token"))
		i.Refreshes++
		send(w, http.StatusOK, i.pair())
	default:
		send(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
	}
}

// pair issues the next access and refresh tokens; i.mu is held.
func (i *Issuer) pair() map[string]any {
	i.issued++
	n := strconv.Itoa(i.issued)
	i.refresh["refresh-"+n] = true
	return map[string]any{"access_token": "access-" + n, "token_type": "Bearer", "expires_in": 3600,
		"refresh_token": "refresh-" + n, "scope": "openid profile"}
}

// Revoke ends every session the issuer opened, so the next refresh is
// refused.
func (i *Issuer) Revoke() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.refresh = map[string]bool{}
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
