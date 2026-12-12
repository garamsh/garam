package hostworkspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// openaiTokenURL is where OpenAI's refresh token is exchanged, for Codex's login and for opencode's
// OpenAI one. It is a constant of the daemon, never read from a token or a login file, so a login
// file cannot name where the refresh token is sent (bot ADR 0069).
const openaiTokenURL = "https://auth.openai.com/oauth/token"

// renewMargin is how long before an access token ends the daemon renews it: a workspace that starts
// holds a token that lasts at least this long, and the timer renews well inside it.
const renewMargin = 30 * time.Minute

// maxTokenResponse is the most of the issuer's answer that is read.
const maxTokenResponse = 1 << 20

// refresher exchanges a refresh token with the issuer. The daemon is its one holder: no workspace
// copy carries a refresh token (bot ADR 0069).
type refresher struct {
	client   *http.Client
	endpoint string
	now      func() time.Time
}

// defaultRefresher talks to OpenAI. A redirect is refused, so the refresh token is sent to the one
// address and no other.
var defaultRefresher = &refresher{
	client: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	},
	endpoint: openaiTokenURL,
	now:      time.Now,
}

// tokenGrant is what the issuer answers a refresh with.
type tokenGrant struct {
	IDToken      string `json:"id_token"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// exchange trades refreshToken for new tokens. An error says what failed and carries neither the
// token nor the issuer's answer.
func (r *refresher) exchange(ctx context.Context, clientID, refreshToken string) (tokenGrant, error) {
	body, err := json.Marshal(map[string]string{
		"client_id":     clientID,
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
		"scope":         "openid profile email",
	})
	if err != nil {
		return tokenGrant{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return tokenGrant{}, errors.New("build the refresh request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return tokenGrant{}, errors.New("the issuer could not be reached")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxTokenResponse+1))
	if err != nil || len(raw) > maxTokenResponse {
		return tokenGrant{}, errors.New("the issuer's answer cannot be read")
	}
	if res.StatusCode != http.StatusOK {
		return tokenGrant{}, fmt.Errorf("the issuer refused the refresh: %s", res.Status)
	}
	var g tokenGrant
	if err := json.Unmarshal(raw, &g); err != nil || g.AccessToken == "" {
		return tokenGrant{}, errors.New("the issuer's answer holds no access token")
	}

	return g, nil
}

// engineTokens is how the daemon handles one engine's refresh token.
type engineTokens struct {
	// strip answers the login file as a workspace's copy holds it: every refresh token emptied.
	strip func(raw []byte) ([]byte, error)
	// renew answers the login file with its access tokens renewed through the issuer, and whether it
	// changed it. It makes no judgement of whose account the answer is: the caller compares it with
	// the account the import recorded.
	renew func(ctx context.Context, r *refresher, raw []byte) ([]byte, bool, error)
}

// tokensOf is the engines the daemon copies a login of, by harness.
var tokensOf = map[string]engineTokens{
	"codex":    {strip: stripCodex, renew: renewCodex},
	"opencode": {strip: stripOpencode, renew: renewOpencode},
}

// object is a JSON object whose members the daemon does not read stay as they were.
type object map[string]json.RawMessage

func (o object) str(key string) string {
	var s string
	_ = json.Unmarshal(o[key], &s)

	return s
}

func (o object) setStr(key, v string) {
	o[key], _ = json.Marshal(v)
}

func (o object) obj(key string) (object, bool) {
	var out object
	if err := json.Unmarshal(o[key], &out); err != nil || out == nil {
		return nil, false
	}

	return out, true
}

func (o object) setObj(key string, v object) {
	o[key], _ = json.Marshal(v)
}

// expiry is when a token's own exp claim says it ends; false where it says none.
func expiry(token string) (time.Time, bool) {
	c, err := claims(token)
	if err != nil {
		return time.Time{}, false
	}
	exp, ok := c["exp"].(float64)
	if !ok || exp <= 0 {
		return time.Time{}, false
	}

	return time.Unix(int64(exp), 0), true
}

// codexStaleAfter is how old a Codex login's last refresh may be, where none of its tokens says
// when it ends, before the daemon renews it: the age at which Codex itself refreshes.
const codexStaleAfter = 8 * 24 * time.Hour

// due reports whether the login ends within the margin. The tokens' own exp claims say; where none
// of them says one, the end the login file records (fallback) does, and where that is unknown too
// (the zero time) the daemon renews rather than guess.
func (r *refresher) due(fallback time.Time, tokens ...string) bool {
	known := false
	for _, t := range tokens {
		if t == "" {
			continue
		}
		if end, ok := expiry(t); ok {
			known = true
			if end.Sub(r.now()) < renewMargin {
				return true
			}
		}
	}
	if known {
		return false
	}

	return fallback.IsZero() || fallback.Sub(r.now()) < renewMargin
}

// endOf is the end a login file records as a count of seconds or of milliseconds since the epoch;
// the zero time where it records none.
func endOf(raw json.RawMessage) time.Time {
	var n int64
	if json.Unmarshal(raw, &n) != nil || n <= 0 {
		return time.Time{}
	}
	if n > 1e11 {
		return time.UnixMilli(n)
	}

	return time.Unix(n, 0)
}

// clientOf is the OAuth client a token was issued to: its client_id claim, else its audience.
func clientOf(tokens ...string) string {
	for _, t := range tokens {
		c, err := claims(t)
		if err != nil {
			continue
		}
		if id, _ := c["client_id"].(string); id != "" {
			return id
		}
		switch aud := c["aud"].(type) {
		case string:
			if aud != "" {
				return aud
			}
		case []any:
			for _, a := range aud {
				if id, _ := a.(string); id != "" {
					return id
				}
			}
		}
	}

	return ""
}

func stripCodex(raw []byte) ([]byte, error) {
	var auth object
	if err := json.Unmarshal(raw, &auth); err != nil {
		return nil, errors.New("auth.json is not a JSON object")
	}
	if tokens, ok := auth.obj("tokens"); ok {
		if _, has := tokens["refresh_token"]; has {
			tokens.setStr("refresh_token", "")
			auth.setObj("tokens", tokens)
		}
	}

	return json.Marshal(auth)
}

func renewCodex(ctx context.Context, r *refresher, raw []byte) ([]byte, bool, error) {
	var auth object
	if err := json.Unmarshal(raw, &auth); err != nil {
		return nil, false, errors.New("auth.json is not a JSON object")
	}
	tokens, ok := auth.obj("tokens")
	if !ok || tokens.str("refresh_token") == "" {
		return raw, false, nil // an API key's login has nothing to renew
	}
	var fallback time.Time
	if at, err := time.Parse(time.RFC3339, auth.str("last_refresh")); err == nil {
		fallback = at.Add(codexStaleAfter)
	}
	if !r.due(fallback, tokens.str("access_token"), tokens.str("id_token")) {
		return raw, false, nil
	}
	client := clientOf(tokens.str("id_token"), tokens.str("access_token"))
	if client == "" {
		return nil, false, errors.New("no token names the client the login was issued to")
	}
	grant, err := r.exchange(ctx, client, tokens.str("refresh_token"))
	if err != nil {
		return nil, false, err
	}
	if grant.IDToken == "" {
		return nil, false, errors.New("the issuer's answer holds no id token")
	}
	tokens.setStr("id_token", grant.IDToken)
	tokens.setStr("access_token", grant.AccessToken)
	if grant.RefreshToken != "" {
		tokens.setStr("refresh_token", grant.RefreshToken)
	}
	auth.setObj("tokens", tokens)
	auth.setStr("last_refresh", r.now().UTC().Format(time.RFC3339))
	out, err := json.Marshal(auth)

	return out, err == nil, err
}

// opencodeEntries reads the array `opencode auth export` prints, each entry's members kept.
func opencodeEntries(raw []byte) ([]object, error) {
	var entries []object
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, errors.New("auth.json is not an array of credentials")
	}

	return entries, nil
}

func stripOpencode(raw []byte) ([]byte, error) {
	entries, err := opencodeEntries(raw)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if v, ok := e.obj("value"); ok && v.str("type") == "oauth" {
			v.setStr("refresh", "")
			e.setObj("value", v)
		}
	}

	return json.Marshal(entries)
}

func renewOpencode(ctx context.Context, r *refresher, raw []byte) ([]byte, bool, error) {
	entries, err := opencodeEntries(raw)
	if err != nil {
		return nil, false, err
	}
	changed := false
	for _, e := range entries {
		v, ok := e.obj("value")
		if !ok || v.str("type") != "oauth" || e.str("integrationID") != "openai" || v.str("refresh") == "" || !r.due(endOf(v["expires"]), v.str("access")) {
			continue
		}
		client := clientOf(v.str("access"))
		if client == "" {
			return nil, false, errors.New("no token names the client the login was issued to")
		}
		grant, err := r.exchange(ctx, client, v.str("refresh"))
		if err != nil {
			return nil, false, err
		}
		v.setStr("access", grant.AccessToken)
		if grant.RefreshToken != "" {
			v.setStr("refresh", grant.RefreshToken)
		}
		// opencode's own unit for the end of the access token is kept: milliseconds where the old
		// value is one, seconds where it is not.
		end, ok := expiry(grant.AccessToken)
		if !ok {
			if grant.ExpiresIn <= 0 {
				return nil, false, errors.New("the issuer's answer says when the access token ends nowhere")
			}
			end = r.now().Add(time.Duration(grant.ExpiresIn) * time.Second)
		}
		var old int64
		_ = json.Unmarshal(v["expires"], &old)
		if old > 1e11 {
			v["expires"], _ = json.Marshal(end.UnixMilli())
		} else {
			v["expires"], _ = json.Marshal(end.Unix())
		}
		e.setObj("value", v)
		changed = true
	}
	if !changed {
		return raw, false, nil
	}
	out, err := json.Marshal(entries)

	return out, err == nil, err
}
