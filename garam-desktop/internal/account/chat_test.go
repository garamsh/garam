package account_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/message"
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
				"instance": "grn:acme/iam/instance/default", "instanceName": "default",
			}}})
		case path == "/v1/orgs/acme/chat/messages" && r.Method == http.MethodPost:
			var draft struct {
				To        string `json:"to"`
				Body      string `json:"body"`
				RequestID string `json:"requestId"`
			}
			if json.NewDecoder(r.Body).Decode(&draft) != nil || draft.To != helperBot {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]string{"kind": "permission_denied", "detail": "insufficient role"})
				return true
			}
			m := map[string]any{
				"id": "m-1", "kind": "chat", "sender": "grn:user:u-1", "recipient": draft.To,
				"toGroup": false, "body": draft.Body, "sentAt": at, "requestId": draft.RequestID,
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
	c := signedIn(t, f)

	bots, err := c.ChatBots(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []account.ChatBot{{
		GRN: helperBot, Org: "acme", Name: "helper", Namespace: "org-acme",
		Instance: "grn:acme/iam/instance/default", InstanceName: "default",
	}}, bots)
}

func TestPostChat_SaysItToTheBotAndChatMessagesReadsItBack(t *testing.T) {
	f := newFake()
	chatPlatform(f)
	c := signedIn(t, f)

	sent, err := c.PostChat(t.Context(), "acme", helperBot, "summarize the release", "", "r-1")
	require.NoError(t, err)
	assert.Equal(t, helperBot, sent.Recipient)
	assert.Equal(t, "summarize the release", sent.Body)
	assert.Equal(t, "r-1", sent.RequestID)

	got, _, _, err := c.ChatMessages(t.Context(), "acme", helperBot, "")
	require.NoError(t, err)
	assert.Equal(t, []account.ChatMessage{sent}, got)
}

func TestChatMessages_SaysWhatABotsTaskFailedFor(t *testing.T) {
	f := newFake()
	kept := chatPlatform(f)
	*kept = append(*kept, map[string]any{
		"id": "m-2", "kind": "chat", "sender": helperBot, "recipient": "grn:user:u-1", "toGroup": false,
		"body": "I could not do this.", "sentAt": time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC),
		"failure": map[string]any{"reason": "usageLimit", "alone": true},
	})
	c := signedIn(t, f)

	got, _, _, err := c.ChatMessages(t.Context(), "acme", helperBot, "")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, &account.ChatFailure{Reason: "usageLimit", Alone: true}, got[0].Failure)
}

func TestPostChat_PassesOnTheRefusalOfABotThePersonMayNotChatWith(t *testing.T) {
	f := newFake()
	chatPlatform(f)
	c := signedIn(t, f)

	_, err := c.PostChat(t.Context(), "acme", "grn:acme/iam/bot/decl-payroll", "pay them", "", "r-1")

	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied), "%v", err)
}

func TestChatMessages_NamesTheServicesWhoseContentAMessageHolds(t *testing.T) {
	f := newFake()
	kept := chatPlatform(f)
	c := signedIn(t, f)
	*kept = append(*kept, map[string]any{
		"id": "m-2", "kind": "chat", "sender": helperBot, "recipient": "grn:user:u-1",
		"toGroup": false, "body": "Two tasks are late.", "sentAt": time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC),
		"contentFrom": []map[string]any{{
			"connection":  "asana",
			"attribution": map[string]any{"name": "Asana", "url": "https://asana.com", "mark": "asana"},
		}},
	})

	got, _, _, err := c.ChatMessages(t.Context(), "acme", helperBot, "")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t,
		[]message.ContentSource{{Name: "Asana", URL: "https://asana.com", Mark: "asana"}},
		got[0].ContentFrom)
}
