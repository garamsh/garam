// Package clusterconnection speaks interface 4, cluster-connection
// v1alpha1, to garam, with garam's machine-token.v2 exchange. The wire
// follows garam-bot's cluster connector (ADR-0210).
package clusterconnection

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	prefix           = "/cluster-connection/v1alpha1"
	registrationPath = prefix + "/registrations"
	keysPath         = prefix + "/clusters/self/keys"
	// requestTimeout bounds each request.
	requestTimeout = 30 * time.Second
	// maxAnswer bounds an answer read.
	maxAnswer = 64 << 10
	// signedLifetime is exp - iat of every JWS signed here.
	signedLifetime = time.Minute
	// jtiBytes is the random length of a jti: 256 bits.
	jtiBytes = 32
	// minWait and maxWait bound a Retry-After (T-6).
	minWait = time.Second
	maxWait = time.Minute
)

// Config is what a Client is built from.
type Config struct {
	// BaseURL is the cluster-connection base URL, with no trailing
	// slash (T-3).
	BaseURL string
	// RootPEM holds the roots garam's certificate chains to; empty
	// trusts the system's (T-2).
	RootPEM []byte
	// Version is the connector's version, sent at registration.
	Version string
	// Now defaults to the clock.
	Now func() time.Time
}

// Client is an identity.Garam over HTTPS.
type Client struct {
	cfg  Config
	http *http.Client
	// held sends long polls, which carry their own deadline.
	held *http.Client
}

var _ identity.Garam = (*Client)(nil)

// New answers a Client that trusts the configured root alone and
// follows no redirect.
func New(cfg Config) (*Client, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	transport := &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if len(cfg.RootPEM) > 0 {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(cfg.RootPEM) {
			return nil, errorx.New(errorx.KindInvalidArgument,
				"the root file holds no certificate")
		}
		transport.TLSClientConfig.RootCAs = roots
	}
	refuseRedirect := func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	// A bounded call is traced (#2961); a long poll is not, since it is
	// the connector's idle wait rather than a request of any trace's.
	bounded := &http.Client{
		Transport:     otelhttp.NewTransport(transport),
		Timeout:       requestTimeout,
		CheckRedirect: refuseRedirect,
	}
	held := &http.Client{Transport: transport, CheckRedirect: refuseRedirect}
	return &Client{cfg: cfg, http: bounded, held: held}, nil
}

// Register presents the token with key's public half (REG-1).
func (c *Client) Register(ctx context.Context,
	token identity.RegistrationToken,
	key *rsa.PublicKey) (identity.Record, error) {
	response, body, err := c.postJSON(ctx, registrationPath, "", map[string]any{
		"registrationToken": string(token),
		"jwk":               publicJWK(key),
		"connector":         map[string]string{"version": c.cfg.Version},
	})
	if err != nil {
		return identity.Record{}, err
	}
	if err := statusError(response); err != nil {
		// A 401 here is registration_refused (REG-4), and a 409 is as
		// final as any refusal.
		if errorx.IsKind(err, errorx.KindUnauthenticated) ||
			errorx.IsKind(err, errorx.KindAborted) {
			return identity.Record{}, identity.ErrRefused
		}
		return identity.Record{}, err
	}
	var answered struct {
		Cluster  string `json:"cluster"`
		ClientID string `json:"clientId"`
		TokenURL string `json:"tokenUrl"`
	}
	if json.Unmarshal(body, &answered) != nil || answered.Cluster == "" ||
		answered.ClientID == "" || !isHTTPS(answered.TokenURL) {
		return identity.Record{}, errorx.Wrap(identity.ErrUnanswered,
			"registration answered no record")
	}
	return identity.Record{GRN: answered.Cluster, ClientID: answered.ClientID,
		TokenURL: answered.TokenURL}, nil
}

// Rotate sends ROT-1's request with freshly signed JWSs: an
// authorization by the current key and a proof by the successor.
func (c *Client) Rotate(ctx context.Context, r identity.Rotation) error {
	successor, err := thumbprint(&r.Successor.PublicKey)
	if err != nil {
		return err
	}
	audience := c.cfg.BaseURL + keysPath
	authorization, err := c.sign(r.Key, "key-rotation+jwt",
		r.Record.ClientID, audience, successor)
	if err != nil {
		return err
	}
	proof, err := c.sign(r.Successor, "key-proof+jwt",
		r.Record.ClientID, audience, "")
	if err != nil {
		return err
	}
	response, _, err := c.postJSON(ctx, keysPath, r.Bearer, map[string]any{
		"jwk":           publicJWK(&r.Successor.PublicKey),
		"authorization": authorization,
		"proof":         proof,
	})
	if err != nil {
		return err
	}
	return statusError(response)
}

// postJSON sends body to path, with bearer where one is given.
func (c *Client) postJSON(ctx context.Context, path, bearer string,
	body any) (*http.Response, []byte, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, nil, errorx.Wrap(err, "encode a request",
			errorx.KindInternal)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.cfg.BaseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return nil, nil, errorx.Wrap(err, "build a request",
			errorx.KindInternal)
	}
	request.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	return c.do(request)
}

// do sends request and reads its answer.
func (c *Client) do(request *http.Request) (*http.Response, []byte, error) {
	return c.read(c.http, request, maxAnswer)
}

// read sends request by client and reads at most limit of its answer.
func (c *Client) read(client *http.Client, request *http.Request,
	limit int64) (*http.Response, []byte, error) {
	response, err := client.Do(request)
	if err != nil {
		return nil, nil, unanswered(err)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit))
	closeErr := response.Body.Close()
	if err != nil || closeErr != nil {
		return nil, nil, unanswered(errorx.New(errorx.KindUnavailable,
			"the answer was cut short"))
	}
	return response, body, nil
}

func unanswered(cause error) error {
	// The cause is text only: callers branch on ErrUnanswered.
	return errorx.Wrap(identity.ErrUnanswered, cause.Error())
}

// statusError reads an answer by its status alone (T-5).
func statusError(response *http.Response) error {
	switch status := response.StatusCode; {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusTooManyRequests:
		return &identity.ThrottledError{
			After: retryAfter(response.Header.Get("Retry-After"))}
	case status == http.StatusUnauthorized:
		return identity.ErrUnauthorized
	case status == http.StatusConflict:
		return identity.ErrKeyConflict
	case status >= 400 && status < 500:
		return errorx.Wrap(identity.ErrRefused,
			"answered "+strconv.Itoa(status))
	default:
		return errorx.Wrap(identity.ErrUnanswered,
			"answered "+strconv.Itoa(status))
	}
}

// retryAfter reads Retry-After's seconds within T-6's bounds.
func retryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	switch {
	case err != nil || seconds < 1:
		return minWait
	case seconds > int(maxWait/time.Second):
		return maxWait
	}
	return time.Duration(seconds) * time.Second
}

func isHTTPS(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

// publicJWK is the public half of a key, alone (REG-2).
func publicJWK(key *rsa.PublicKey) jose.JSONWebKey {
	return jose.JSONWebKey{Key: key, Algorithm: string(jose.RS256), Use: "sig"}
}

// thumbprint is a key's RFC 7638 SHA-256 thumbprint: its kid.
func thumbprint(key *rsa.PublicKey) (string, error) {
	sum, err := (&jose.JSONWebKey{Key: key}).Thumbprint(crypto.SHA256)
	if err != nil {
		return "", errorx.Wrap(err, "compute a thumbprint",
			errorx.KindInternal)
	}
	return base64.RawURLEncoding.EncodeToString(sum), nil
}

type claims struct {
	jwt.Claims
	JKT string `json:"jkt,omitempty"`
}

// sign makes one compact JWS by key for client and audience, carrying
// jkt where set.
func (c *Client) sign(key *rsa.PrivateKey, typ jose.ContentType,
	client, audience, jkt string) (string, error) {
	kid, err := thumbprint(&key.PublicKey)
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256,
			Key: jose.JSONWebKey{Key: key, KeyID: kid}},
		(&jose.SignerOptions{}).WithType(typ))
	if err != nil {
		return "", errorx.Wrap(err, "prepare a signer", errorx.KindInternal)
	}
	nonce := make([]byte, jtiBytes)
	if _, err := rand.Read(nonce); err != nil {
		return "", errorx.Wrap(err, "draw a jti", errorx.KindInternal)
	}
	issued := c.cfg.Now().Truncate(time.Second)
	signed, err := jwt.Signed(signer).Claims(claims{
		Claims: jwt.Claims{
			Issuer:   client,
			Subject:  client,
			Audience: jwt.Audience{audience},
			IssuedAt: jwt.NewNumericDate(issued),
			Expiry:   jwt.NewNumericDate(issued.Add(signedLifetime)),
			ID:       base64.RawURLEncoding.EncodeToString(nonce),
		},
		JKT: jkt,
	}).Serialize()
	if err != nil {
		return "", errorx.Wrap(err, "sign", errorx.KindInternal)
	}
	return signed, nil
}
