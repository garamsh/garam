// Package oauth makes the bot token exchange (RFC 8693) at garam's
// token endpoint.
package oauth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/connector/internal/bottoken"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	grantTokenExchange = "urn:ietf:params:oauth:grant-type:token-exchange"
	tokenTypeBot       = "urn:garam:params:oauth:token-type:bot"
	tokenTypeAccess    = "urn:ietf:params:oauth:token-type:access_token"
	requestTimeout     = 10 * time.Second
	maxAnswer          = 64 << 10
)

// Client is a bottoken.Garam over HTTPS.
type Client struct{ http *http.Client }

var _ bottoken.Garam = (*Client)(nil)

// New answers a Client that trusts the one root in rootPEM, or the
// system's roots where it is empty. It follows no redirect: the
// request carries the connector's token.
func New(rootPEM []byte) (*Client, error) {
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	if len(rootPEM) > 0 {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(rootPEM) {
			return nil, errorx.New(errorx.KindInvalidArgument,
				"the root file holds no certificate")
		}
		transport.TLSClientConfig.RootCAs = roots
	}
	return &Client{http: &http.Client{Timeout: requestTimeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}}, nil
}

// Exchange sends one exchange.
func (c *Client) Exchange(ctx context.Context,
	exchange bottoken.Exchange) (bottoken.Token, string, error) {
	if !strings.HasPrefix(exchange.TokenURL, "https://") {
		return bottoken.Token{}, "", errorx.Wrap(bottoken.ErrUnavailable,
			"the token URL is not https")
	}
	form := url.Values{
		"grant_type":         {grantTokenExchange},
		"subject_token":      {exchange.Subject},
		"subject_token_type": {tokenTypeBot},
		"actor_token":        {exchange.Actor},
		"actor_token_type":   {tokenTypeAccess},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		exchange.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return bottoken.Token{}, "", errorx.Wrap(bottoken.ErrUnavailable,
			err.Error())
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("DPoP", exchange.Proof)
	response, err := c.http.Do(request)
	if err != nil {
		return bottoken.Token{}, "", errorx.Wrap(bottoken.ErrUnavailable,
			err.Error())
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if closeErr := response.Body.Close(); err != nil || closeErr != nil {
		return bottoken.Token{}, "", errorx.Wrap(bottoken.ErrUnavailable,
			"garam's answer was cut short")
	}
	token, err := read(response, body)
	return token, response.Header.Get("DPoP-Nonce"), err
}

// read maps garam's answer (BOT-2). No error quotes the body.
func read(response *http.Response, body []byte) (bottoken.Token, error) {
	status := response.StatusCode
	var answer struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
		Error       string `json:"error"`
	}
	parsed := json.Unmarshal(body, &answer) == nil
	switch {
	case status == http.StatusOK:
		if !parsed || answer.AccessToken == "" ||
			answer.TokenType != "DPoP" || answer.ExpiresIn <= 0 {
			return bottoken.Token{}, errorx.Wrap(bottoken.ErrUnavailable,
				"garam answered no DPoP token")
		}
		return bottoken.Token{Value: answer.AccessToken,
			Type:      answer.TokenType,
			ExpiresIn: time.Duration(answer.ExpiresIn) * time.Second}, nil
	case status == http.StatusTooManyRequests:
		seconds, err := strconv.Atoi(response.Header.Get("Retry-After"))
		if err != nil || seconds < 0 {
			seconds = 0
		}
		return bottoken.Token{}, &bottoken.LimitedError{
			After: time.Duration(seconds) * time.Second}
	case status == http.StatusUnauthorized:
		return bottoken.Token{}, bottoken.ErrActorRefused
	case answer.Error == bottoken.CodeUseNonce ||
		answer.Error == bottoken.CodeInvalidProof:
		return bottoken.Token{}, &bottoken.ProofError{Code: answer.Error}
	case status == http.StatusBadRequest &&
		(answer.Error == "invalid_request" || answer.Error == "invalid_grant"):
		return bottoken.Token{}, bottoken.ErrRefused
	}
	return bottoken.Token{}, errorx.Wrap(bottoken.ErrUnavailable,
		"garam answered "+strconv.Itoa(status))
}
