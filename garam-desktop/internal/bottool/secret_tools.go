package bottool

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

var secretTools = [...]Tool{
	{
		Name: ListSecrets,
		Description: "List the owner's secrets, such as API keys, by name, with the sites each may be sent to " +
			"and whether you are given it. You never see a secret's value: send_with_secret puts it in for you. " +
			"A secret given to you that this PC's egress gateway keeps also has a standIn: write it where the value " +
			"goes in a request your own code sends to one of its sites, and the gateway puts the value in as the " +
			"request leaves.",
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
	// StandIn is what the bot writes in place of the value in a request
	// to one of the sites, which the PC's egress gateway puts the value
	// in for (ADR-0324): an HTTP secret's given to the bot, whose copy
	// the gateway keeps, and empty otherwise.
	StandIn string `json:"standIn,omitempty"`
}

// listSecrets lists every secret, whether the calling bot is given it,
// and the stand-in of each HTTP secret whose copy the gateway keeps for
// the bot. A gateway that does not answer leaves the stand-ins out, as
// send_with_secret still reaches the sites.
func (s *service) listSecrets(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	all, err := s.secrets.List(ctx)
	if err != nil {
		return nil, err
	}
	bound, err := s.secrets.Bindings(ctx)
	if err != nil && !errors.Is(err, secret.ErrGateway) {
		return nil, err
	}
	standIns := map[string]string{}
	// A stand-in is a Bot's at the daemon: a chat's side Bot has its own.
	for _, b := range bound[cmp.Or(c.As, c.Bot)] {
		if b.Model == "" {
			standIns[b.Secret] = b.Placeholder
		}
	}
	listed := []secretSummary{}
	for _, k := range all {
		given := slices.ContainsFunc(k.Uses, func(u secret.Use) bool { return u.Bot == c.Bot })
		listed = append(listed, secretSummary{ID: k.ID, Name: k.Name, Sites: k.Sites, Given: given, StandIn: standIns[k.ID]})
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
