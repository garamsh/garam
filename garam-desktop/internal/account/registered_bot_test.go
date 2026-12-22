package account_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// tellingAI tells a garam that answers status and body which AI the bot
// runs on, and reads back what garam was sent.
func tellingAI(t *testing.T, ai registeredbot.AI, status int, contentType, body string) (sent string, told time.Time, err error) {
	t.Helper()
	garam := newFake()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orgs/acme/registered-bots/reg-1/ai" {
			garam.ServeHTTP(w, r)
			return
		}
		read, _ := io.ReadAll(r.Body)
		sent = r.Method + " " + string(read)
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	told, err = account.RegisteredBots{Client: client}.SetAI(t.Context(), "acme", "reg-1", ai)
	return sent, told, err
}

func TestSetAI_TellsWhatIsKnownAndAnswersWhenGaramWasTold(t *testing.T) {
	const answer = `"active","ai":{"engine":"claude-code","reportedBy":"pc","reportedAt":"2026-12-23T09:00:00Z"}}`
	for _, tc := range []struct {
		name string
		ai   registeredbot.AI
		sent string
	}{
		{
			"all of it",
			registeredbot.AI{Engine: "claude-code", Company: "Anthropic", Model: "claude-opus-5-5"},
			`{"engine":"claude-code","company":"Anthropic","model":"claude-opus-5-5"}`,
		},
		{"an engine alone", registeredbot.AI{Engine: "opencode"}, `{"engine":"opencode"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sent, told, err := tellingAI(t, tc.ai, 200, asJSON, record+answer)

			require.NoError(t, err)
			require.True(t, len(sent) > 4)
			assert.Equal(t, "PUT ", sent[:4])
			assert.JSONEq(t, tc.sent, sent[4:])
			assert.True(t, time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC).Equal(told))
		})
	}
}

func TestSetAI_AServerWithoutTheRouteIsUntoldAndARefusalIsNot(t *testing.T) {
	for _, tc := range []struct {
		name              string
		status            int
		contentType, body string
		untold            bool
	}{
		{"no such route", 404, "text/plain", "404 page not found\n", true},
		{"no such registration", 404, problemJSON, `{"type":"about:blank","title":"x","kind":"not_found","status":404,"detail":"no such registration"}`, false},
		{"a refusal", 403, problemJSON, `{"type":"about:blank","title":"x","kind":"permission_denied","status":403,"detail":"not yours"}`, false},
		{"an outage", 503, "", "", false},
		{"an answer with no AI", 200, asJSON, record + `"active"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := tellingAI(t, registeredbot.AI{Engine: "codex"}, tc.status, tc.contentType, tc.body)

			require.Error(t, err)
			if tc.untold {
				assert.ErrorIs(t, err, registeredbot.ErrUntold)
			} else {
				assert.NotErrorIs(t, err, registeredbot.ErrUntold)
			}
		})
	}
}
