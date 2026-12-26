package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// TestBotContacts_WritesToOneByItsRoute has each address sent to where
// garam takes it, with the bot's token for sending alone.
func TestBotContacts_WritesToOneByItsRoute(t *testing.T) {
	for name, tt := range map[string]struct {
		tool, to, route, body string
	}{
		"a bot":    {bottool.SendMail, "grn:acme/iam/bot/refund", "/v1/orgs/acme/registered-bots/refund/mail", `{"body":"hi"}`},
		"a seat":   {bottool.SendMail, "grn:acme/iam/seat/2e", "/v1/orgs/acme/seats/2e/mail", `{"body":"hi"}`},
		"a person": {bottool.SendChat, "grn:root/iam/user/kim", "/v1/orgs/acme/registered-bots/keeper/chat/messages", `{"to":"grn:root/iam/user/kim","body":"hi"}`},
	} {
		t.Run(name, func(t *testing.T) {
			status, said := http.StatusCreated, `{"id":"g1"}`
			var routes, bodies []string
			do, taken := toolsOver(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				routes, bodies = append(routes, r.Method+" "+r.URL.Path), append(bodies, string(body))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(said))
			}))
			arguments, err := json.Marshal(map[string]string{"to": tt.to, "text": "hi"})
			require.NoError(t, err)

			sent := do(tt.tool, string(arguments))
			require.False(t, sent.Failed, sent.Text)
			assert.JSONEq(t, `{"id":"g1","state":"sent"}`, sent.Text)
			assert.Equal(t, []string{"POST " + tt.route}, routes)
			assert.JSONEq(t, tt.body, bodies[0])
			for _, c := range taken.seen() {
				assert.Equal(t, []string{"iam:message.send"}, c.Scope)
			}

			status, said = http.StatusNotFound, `{"kind":"not_found","detail":"no such bot"}`
			refused := do(tt.tool, string(arguments))
			assert.True(t, refused.Failed)
			assert.Contains(t, refused.Text, "garam refused it: 404 Not Found")

			status, said = http.StatusBadGateway, ``
			unsure := do(tt.tool, string(arguments))
			assert.True(t, unsure.Failed)
			assert.Contains(t, unsure.Text, "it is not known whether it was done")
			assert.Len(t, routes, 3, "it is never sent again")
		})
	}
}
