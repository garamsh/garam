package oauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

const (
	// callbackPath is the loopback redirect URI's path.
	callbackPath = "/callback"
	// codeWait is how long a sign-in by a code listens for the browser.
	codeWait = 10 * time.Minute
	// clientName is what the provider's approval page calls the client
	// registered for a sign-in.
	clientName = "Garam Desktop"
)

// returned is what the browser brought back: a code, or why there is
// none.
type returned struct {
	code string
	err  error
}

// loopback takes the browser's return of one sign-in.
type loopback struct {
	listener net.Listener
	issuer   string
	state    string
	answered atomic.Bool
	answer   chan returned
}

// authorize opens a listener on a port of 127.0.0.1 the system picks
// (RFC 8252 §7.3), registers a client redirecting there, and answers the
// authorization request the owner approves. The Device's Await closes
// the listener as it returns.
func (c Client) authorize(ctx context.Context, p connectors.Provider) (connectors.Device, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return connectors.Device{}, fmt.Errorf("%w: listening for the browser: %v", connectors.ErrSignInFailed, err)
	}
	redirect := "http://" + listener.Addr().String() + callbackPath
	client, err := c.register(ctx, p, redirect)
	if err != nil {
		_ = listener.Close()
		return connectors.Device{}, err
	}
	// rand.Text is 26 characters of base32, under the 43 RFC 7636 §4.1
	// asks of a verifier.
	verifier := rand.Text() + rand.Text()
	l := &loopback{listener: listener, issuer: p.Issuer, state: rand.Text(), answer: make(chan returned, 1)}
	sum := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {client},
		"redirect_uri":          {redirect},
		"state":                 {l.state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		// RFC 8707: the token is for the provider's MCP server.
		"resource": {p.ServerURL},
	}
	if len(p.Scopes) > 0 {
		query.Set("scope", strings.Join(p.Scopes, " "))
	}
	server := &http.Server{Handler: l, ReadHeaderTimeout: 10 * time.Second}
	server.SetKeepAlivesEnabled(false)
	go func() { _ = server.Serve(listener) }()
	expires := c.Now().Add(codeWait)
	await := func(ctx context.Context) (connectors.Tokens, error) {
		ctx, cancel := context.WithTimeout(ctx, codeWait)
		defer cancel()
		defer func() {
			_ = listener.Close()
			// The answer that ended the wait may still be being written,
			// and a connection that asks nothing would hold the end up.
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = server.Shutdown(ctx)
				_ = server.Close()
			}()
		}()
		var back returned
		select {
		case <-ctx.Done():
			return connectors.Tokens{}, ctx.Err()
		case back = <-l.answer:
		}
		if back.err != nil {
			return connectors.Tokens{}, back.err
		}
		a, err := c.post(ctx, p.TokenURL, url.Values{
			"grant_type":    {"authorization_code"},
			"client_id":     {client},
			"code":          {back.code},
			"redirect_uri":  {redirect},
			"code_verifier": {verifier},
			"resource":      {p.ServerURL},
		})
		if err != nil {
			return connectors.Tokens{}, err
		}
		if a.Error != "" {
			return connectors.Tokens{}, refusal(a, back.code, verifier)
		}
		t, err := tokens(a)
		t.Client = client
		return t, err
	}
	return connectors.Device{
		VerificationURI: p.AuthorizeURL + "?" + query.Encode(),
		ExpiresAt:       expires,
		Await:           await,
	}, nil
}

// ServeHTTP takes the browser's return. Another path, or a state not
// this sign-in's, is refused and the listener waits on; the first return
// of this state is the answer, after which it listens no more.
func (l *loopback) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.URL.Path != callbackPath {
		http.NotFound(w, r)
		return
	}
	// A page of another name made to resolve to this PC is refused.
	if r.Host != l.listener.Addr().String() {
		http.Error(w, "This sign-in was not started by garam on this computer.", http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	if len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(l.state)) != 1 {
		http.Error(w, "This sign-in was not started by garam on this computer.", http.StatusBadRequest)
		return
	}
	if !l.answered.CompareAndSwap(false, true) {
		http.Error(w, "This sign-in has already finished.", http.StatusConflict)
		return
	}
	_ = l.listener.Close()
	var back returned
	switch {
	// A code is taken only with the issuer's name (RFC 9207); an error
	// that names no issuer at all is still said as what it is.
	case (len(q["iss"]) != 0 || q.Get("error") == "") && (len(q["iss"]) != 1 || q.Get("iss") != l.issuer):
		back.err = fmt.Errorf("%w: the return names another issuer", connectors.ErrSignInFailed)
	case q.Get("error") == "access_denied":
		back.err = connectors.ErrSignInRefused
	case q.Get("error") != "":
		back.err = refusal(answer{Error: q.Get("error"), ErrorDescription: q.Get("error_description")})
	case len(q["code"]) != 1 || q.Get("code") == "":
		back.err = fmt.Errorf("%w: the return holds no code", connectors.ErrSignInFailed)
	default:
		back.code = q.Get("code")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if back.err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintln(w, "garam could not connect. Go back to the app to try again.")
	} else {
		_, _ = fmt.Fprintln(w, "Go back to garam. You can close this tab.")
	}
	l.answer <- back
}

// register registers a public client that redirects to redirect (RFC
// 7591) and answers its identifier.
func (c Client) register(parent context.Context, p connectors.Provider, redirect string) (string, error) {
	metadata, err := json.Marshal(map[string]any{
		"client_name":                clientName,
		"redirect_uris":              []string{redirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	if err != nil {
		return "", fmt.Errorf("%w: %v", connectors.ErrSignInFailed, err)
	}
	ctx, cancel := context.WithTimeout(parent, c.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.RegisterURL, bytes.NewReader(metadata))
	if err != nil {
		return "", fmt.Errorf("%w: %v", connectors.ErrSignInFailed, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", connectors.ErrSignInFailed, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("%w: registering, it answered %d", connectors.ErrSignInFailed, resp.StatusCode)
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			err = fmt.Errorf("%w: %w", connectors.ErrSignInRejected, err)
		}
		return "", err
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&registered); err != nil || registered.ClientID == "" {
		return "", fmt.Errorf("%w: it registered no client", connectors.ErrSignInFailed)
	}
	return registered.ClientID, nil
}
