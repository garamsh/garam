package clusterconnection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// contractHeader and contract are the version every answer of the
	// exchange carries.
	contractHeader = "Garam-Contract-Version"
	contract       = "machine-token.v2"
	assertionType  = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"
)

// Exchange sends one private_key_jwt assertion to the record's
// tokenUrl, over the same root as every other request (AUTH-1).
func (c *Client) Exchange(ctx context.Context,
	signer identity.Signer) (identity.Token, error) {
	record := signer.Record
	assertion, err := c.sign(signer.Key, "JWT", record.ClientID,
		record.TokenURL, "")
	if err != nil {
		return identity.Token{}, err
	}
	form := url.Values{
		"grant_type":            {"client_credentials"},
		"client_id":             {record.ClientID},
		"client_assertion_type": {assertionType},
		"client_assertion":      {assertion},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		record.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return identity.Token{}, errorx.Wrap(err, "build the exchange",
			errorx.KindInternal)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, body, err := c.do(request)
	if err != nil {
		return identity.Token{}, err
	}
	switch status := response.StatusCode; {
	case status == http.StatusOK:
		return readToken(response, body)
	case status == http.StatusTooManyRequests || status >= 500:
		return identity.Token{}, statusError(response)
	}
	var refused struct {
		Error  string `json:"error"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(body, &refused) == nil && refused.Error == "invalid_client" {
		// garam tells the record gone or its key withdrawn apart from
		// every other invalid_client with a reason (interface 4,
		// `OAuthError.reason`); a refusal that names none may be an
		// untimely or replayed assertion, which a retry repairs.
		if refused.Reason == "client_revoked" {
			return identity.Token{}, identity.ErrClientRevoked
		}
		return identity.Token{}, identity.ErrInvalidClient
	}
	return identity.Token{}, errorx.Wrap(identity.ErrRefused,
		"the exchange answered "+strconv.Itoa(response.StatusCode))
}

func readToken(response *http.Response, body []byte) (identity.Token, error) {
	var answered struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if response.Header.Get(contractHeader) != contract ||
		json.Unmarshal(body, &answered) != nil ||
		answered.AccessToken == "" ||
		!strings.EqualFold(answered.TokenType, "Bearer") ||
		answered.ExpiresIn <= 0 {
		return identity.Token{}, errorx.Wrap(identity.ErrUnanswered,
			"the exchange answered no "+contract+" bearer token")
	}
	return identity.Token{Value: answered.AccessToken,
		Lifetime: time.Duration(answered.ExpiresIn) * time.Second}, nil
}
