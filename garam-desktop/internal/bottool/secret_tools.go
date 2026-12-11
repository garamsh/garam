package bottool

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

var secretTools = [...]Tool{
	{
		Name: ListSecrets,
		Description: "List the owner's secrets, such as API keys, by name, with the sites each may be sent to " +
			"and whether you are given it. You never see a secret's value: send_with_secret puts it in for you.",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
	{
		Name: SendWithSecret,
		Description: fmt.Sprintf("Send an HTTPS request with one of the owner's secrets. Write %s in the URL, "+
			"a header or the body where the secret's value goes, such as the header "+
			`"Authorization": "Bearer %s"; the hub puts the value there and sends the request `+
			"only to one of the secret's sites. It answers the status, the headers and the body, at most %d KiB, "+
			"with the value cut out, and follows no redirect. A secret you are not given is refused with the "+
			"reason needs-grant and the owner is asked; once they give it, send again.",
			secret.Placeholder, secret.Placeholder, secret.MaxBodyBytes>>10),
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"secret":{"type":"string","description":"The secret's id, from list_secrets"},` +
			`"method":{"type":"string","enum":["GET","HEAD","POST","PUT","PATCH","DELETE"],` +
			`"description":"The method, GET where it is left out"},` +
			`"url":{"type":"string","description":"An https URL on one of the secret's sites"},` +
			`"headers":{"type":"object","additionalProperties":{"type":"string"},"description":"The request's headers"},` +
			`"body":{"type":"string","description":"The request's body"}},` +
			`"required":["secret","url"],"additionalProperties":false}`),
	},
}

// secretSummary is one secret as a bot sees it.
type secretSummary struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Sites []string `json:"sites"`
	Given bool     `json:"given"`
}

// listSecrets lists every secret and whether the calling bot is given
// it.
func (s *service) listSecrets(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	all, err := s.secrets.List(ctx)
	if err != nil {
		return nil, err
	}
	listed := []secretSummary{}
	for _, k := range all {
		given := slices.ContainsFunc(k.Uses, func(u secret.Use) bool { return u.Bot == c.Bot })
		listed = append(listed, secretSummary{ID: k.ID, Name: k.Name, Sites: k.Sites, Given: given})
	}
	return map[string][]secretSummary{"secrets": listed}, nil
}

// sendWithSecret sends a request with a secret as the calling bot. The
// secret's check runs on every request, so one taken back or removed is
// refused on the next.
func (s *service) sendWithSecret(ctx context.Context, c Call) (any, error) {
	var r secret.Request
	if err := arguments(c, &r); err != nil {
		return nil, err
	}
	return s.secrets.Send(ctx, c.Bot, r)
}
