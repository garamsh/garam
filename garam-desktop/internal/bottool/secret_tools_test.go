package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// standInSecrets holds an HTTP secret and a model key given to mira,
// and the bindings the gateway keeps for them, or err in their place.
type standInSecrets struct {
	err error
}

func (standInSecrets) List(context.Context) ([]secret.Secret, error) {
	return []secret.Secret{
		{ID: "search", Name: "Search", Kind: secret.KindHTTP, Sites: []string{"api.search.example"}, Uses: []secret.Use{{Bot: "mira"}}},
		{ID: "claude", Name: "Claude", Kind: secret.KindModel, Sites: []string{"api.anthropic.com"}, Uses: []secret.Use{{Bot: "mira"}}},
		{ID: "mail", Name: "Mail", Kind: secret.KindHTTP, Sites: []string{"api.mail.example"}, Uses: []secret.Use{{Bot: "noor"}}},
	}, nil
}

func (s standInSecrets) Bindings(context.Context) (map[string][]secret.Binding, error) {
	if s.err != nil {
		return map[string][]secret.Binding{}, s.err
	}
	return map[string][]secret.Binding{
		"mira": {
			{Secret: "search", Placeholder: secret.StandIn("search", "mira"), Sites: []string{"api.search.example"}},
			{Secret: "claude", Placeholder: secret.StandIn("claude", "mira"), Model: secret.ProviderAnthropic},
		},
		"noor":   {{Secret: "mail", Placeholder: secret.StandIn("mail", "noor")}},
		"chat-1": {{Secret: "search", Placeholder: secret.StandIn("search", "chat-1")}},
	}, nil
}

func (standInSecrets) Send(context.Context, string, secret.Request) (secret.Response, error) {
	return secret.Response{}, nil
}

// A bot reads by name the stand-in of each HTTP secret it is given whose
// copy the gateway keeps, and never a value, a model key's stand-in or
// another bot's (ADR-0324).
func TestListSecrets_GivesTheBotItsOwnStandInOfEachHTTPSecret(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, standInSecrets{}, never)

	answer := s.Call(t.Context(), call(bottool.ListSecrets, `{}`))

	require.False(t, answer.Failed, answer.Text)
	assert.JSONEq(t, `{"secrets":[
		{"id":"search","name":"Search","sites":["api.search.example"],"given":true,"standIn":"`+secret.StandIn("search", "mira")+`"},
		{"id":"claude","name":"Claude","sites":["api.anthropic.com"],"given":true},
		{"id":"mail","name":"Mail","sites":["api.mail.example"],"given":false}]}`, answer.Text)

	answer = bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{},
		standInSecrets{err: secret.ErrGateway}, never).Call(t.Context(), call(bottool.ListSecrets, `{}`))
	require.False(t, answer.Failed, "a gateway that does not answer leaves the stand-ins out: %s", answer.Text)
	assert.NotContains(t, answer.Text, "standIn")
}

// A chat's side Bot reads its own stand-ins, which its bot's are not
// (ADR-0505).
func TestListSecrets_GivesAChatsSideBotItsOwnStandIn(t *testing.T) {
	s := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, standInSecrets{}, never)
	c := call(bottool.ListSecrets, `{}`)
	c.As = "chat-1"

	answer := s.Call(t.Context(), c)

	require.False(t, answer.Failed, answer.Text)
	assert.Contains(t, answer.Text, secret.StandIn("search", "chat-1"))
	assert.NotContains(t, answer.Text, secret.StandIn("search", "mira"))
}
