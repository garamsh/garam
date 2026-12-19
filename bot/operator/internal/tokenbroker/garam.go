package tokenbroker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

const (
	// maxAnswer bounds garam's answer: a token, up to 256 hosts and a header.
	maxAnswer = 64 << 10
	// requestTimeout bounds one call to garam. The gateway waits on it, and asks again itself (CTOK-6).
	requestTimeout = 10 * time.Second
)

// HTTPGaram asks garam over interface 4 at BaseURL, with Client carrying the record's token and
// exchanging once more on a 401 (AUTH-1, AUTH-3).
type HTTPGaram struct {
	BaseURL string
	Client  *http.Client
}

// Issue makes CTOK-1's call once, answering the token, a *Refusal for any other answer, or the error
// of no answer. It neither waits nor sends the request again (CTOK-6).
func (g HTTPGaram) Issue(ctx context.Context, request connection.ConnectionTokenRequest) (connection.ConnectionToken, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return connection.ConnectionToken{}, fmt.Errorf("encode the request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(g.BaseURL, "/")+connection.ConnectionTokenPath, bytes.NewReader(body))
	if err != nil {
		return connection.ConnectionToken{}, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := g.Client.Do(req)
	if err != nil {
		return connection.ConnectionToken{}, fmt.Errorf("ask garam: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	if err != nil {
		return connection.ConnectionToken{}, fmt.Errorf("read garam's answer: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		var refused struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(read, &refused)
		return connection.ConnectionToken{}, &Refusal{Status: response.StatusCode, Code: refused.Error}
	}
	var token connection.ConnectionToken
	if len(read) > maxAnswer || json.Unmarshal(read, &token) != nil {
		return connection.ConnectionToken{}, connection.ErrConnectionToken
	}
	return token, nil
}
