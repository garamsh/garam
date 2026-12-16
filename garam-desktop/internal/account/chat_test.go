package account_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

const helperBot = "grn:acme/iam/bot/decl-helper"

// chatPlatform answers the organization chat routes of acme: one bot
// to chat with, and the messages posted to it kept in order.
func chatPlatform(f *fake) *[]map[string]any {
	kept := &[]map[string]any{}
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		switch {
		case path == "/v1/orgs/acme/chat/bots" && r.Method == http.MethodGet:
			send(w, map[string]any{"bots": []map[string]any{{
				"grn": helperBot, "name": "helper", "namespace": "org-acme",
				"instance": "grn:acme/iam/instance/default", "instanceName": "default", "defaultCluster": true,
			}}})
		case path == "/v1/orgs/acme/chat/messages" && r.Method == http.MethodPost:
			var draft struct {
				To   string `json:"to"`
				Body string `json:"body"`
			}
			if json.NewDecoder(r.Body).Decode(&draft) != nil || draft.To != helperBot {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]string{"kind": "permission_denied", "detail": "insufficient role"})
				return true
			}
			m := map[string]any{
				"id": "m-1", "kind": "chat", "sender": "grn:user:u-1", "recipient": draft.To,
				"toGroup": false, "body": draft.Body, "sentAt": at,
			}
			*kept = append(*kept, m)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(m)
		case path == "/v1/orgs/acme/chat/messages" && r.Method == http.MethodGet:
			if r.URL.Query().Get("with") != helperBot {
				w.WriteHeader(http.StatusNotFound)
				return true
			}
			send(w, map[string]any{"messages": *kept, "canPost": true})
		default:
			return false
		}
		return true
	}
	return kept
}

func TestChatBots_ListsTheBotsTheOrganizationLetsThePersonChatWithAndWhereEachRuns(t *testing.T) {
	f := newFake()
	chatPlatform(f)
	c, _ := signedIn(t, f)

	bots, err := c.ChatBots(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []account.ChatBot{{
		GRN: helperBot, Org: "acme", Name: "helper", Namespace: "org-acme",
		Instance: "grn:acme/iam/instance/default", InstanceName: "default", DefaultCluster: true,
	}}, bots)
}

func TestPostChat_SaysItToTheBotAndChatMessagesReadsItBack(t *testing.T) {
	f := newFake()
	chatPlatform(f)
	c, _ := signedIn(t, f)

	sent, err := c.PostChat(t.Context(), "acme", helperBot, "summarize the release")
	require.NoError(t, err)
	assert.Equal(t, helperBot, sent.Recipient)
	assert.Equal(t, "summarize the release", sent.Body)

	got, err := c.ChatMessages(t.Context(), "acme", helperBot)
	require.NoError(t, err)
	assert.Equal(t, []account.ChatMessage{sent}, got)
}

func TestPostChat_PassesOnTheRefusalOfABotThePersonMayNotChatWith(t *testing.T) {
	f := newFake()
	chatPlatform(f)
	c, _ := signedIn(t, f)

	_, err := c.PostChat(t.Context(), "acme", "grn:acme/iam/bot/decl-payroll", "pay them")

	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied), "%v", err)
}
