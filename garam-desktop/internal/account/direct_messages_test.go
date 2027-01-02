package account_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/directmessage"
	"github.com/garamsh/garam/lib/errorx"
)

// messagesGaram is the contract's direct messages, answering as answer
// does and keeping what was asked.
type messagesGaram struct {
	asked []string
	sent  []map[string]any
}

func messagesClient(
	t *testing.T, answer func(w http.ResponseWriter, r *http.Request, path string),
) (*account.Client, *messagesGaram) {
	t.Helper()
	m := &messagesGaram{}
	c, g := botClient(t, nil)
	g.person = func(w http.ResponseWriter, r *http.Request, path string) {
		m.asked = append(m.asked, r.Method+" "+path+"?"+r.URL.RawQuery)
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			var draft map[string]any
			_ = json.Unmarshal(body, &draft)
			m.sent = append(m.sent, draft)
		}
		w.Header().Set("Content-Type", "application/json")
		answer(w, r, path)
	}
	return c, m
}

func answerJSON(w http.ResponseWriter, status int, body any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestOrgRecipients_ReadsEveryPageAsTheServerOrdersIt(t *testing.T) {
	c, g := messagesClient(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		out := map[string]any{"orgs": []any{map[string]any{"org": "acme", "name": "Acme", "state": "read"}}}
		if r.URL.Query().Get("pageToken") == "" {
			out["recipients"] = []any{map[string]any{"org": "acme", "orgName": "Acme",
				"id": "grn:root/iam/user/u-2", "name": "Kim", "kind": "person",
				"lastAt": "2026-12-30T01:00:00Z",
				"teams":  []any{map[string]any{"id": "t", "name": "Sales", "path": []any{}}}}}
			out["nextPageToken"] = "n"
		} else {
			out["recipients"] = []any{map[string]any{"org": "acme", "orgName": "Acme",
				"id": "grn:acme/iam/bot/kai", "kind": "bot", "look": map[string]any{"color": "teal"}}}
		}
		answerJSON(w, http.StatusOK, out)
	})

	got, err := c.OrgRecipients(t.Context(), "ki")

	require.NoError(t, err)
	assert.True(t, got.Offered)
	assert.False(t, got.Truncated)
	require.Len(t, got.Recipients, 2)
	assert.Equal(t, "Sales", got.Recipients[0].Team)
	assert.NotNil(t, got.Recipients[0].LastAt)
	assert.True(t, got.Recipients[1].Bot)
	assert.Equal(t, "teal", got.Recipients[1].Look.Color)
	assert.Equal(t, []string{
		"GET /v1/me/direct-message-recipients?q=ki&pageSize=100",
		"GET /v1/me/direct-message-recipients?q=ki&pageSize=100&pageToken=n",
	}, g.asked)
}

// A server of before, or one with messages off, offers nobody and is no
// failure; any other answer is one.
func TestOrgRecipients_AServerWithoutMessagesOffersNone(t *testing.T) {
	for status, fails := range map[int]bool{
		http.StatusNotFound:           false,
		http.StatusNotImplemented:     false,
		http.StatusServiceUnavailable: true,
	} {
		c, _ := messagesClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
			problem(w, status, "", "refused")
		})

		got, err := c.OrgRecipients(t.Context(), "")

		assert.Equal(t, fails, err != nil, "%d", status)
		assert.False(t, got.Offered, "%d", status)
		assert.Empty(t, got.Recipients)
	}
}

func TestOrgRecipients_SignedOutOffersNone(t *testing.T) {
	c := account.New(newSession(t, "http://127.0.0.1:1", http.DefaultClient))

	got, err := c.OrgRecipients(t.Context(), "")

	require.NoError(t, err)
	assert.False(t, got.Offered)
}

func TestOrgConversation_SaysWhichMessagesAreThePersons(t *testing.T) {
	const other = "grn:root/iam/user/u-2"
	c, g := messagesClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
		message := func(id, from, to string) map[string]any {
			return map[string]any{"id": id, "from": from, "to": to, "body": id,
				"createdAt": "2026-12-30T01:00:00Z", "outside": id == "b"}
		}
		answerJSON(w, http.StatusOK, map[string]any{
			"messages":      []any{message("a", "grn:root/iam/user/u-1", other), message("b", other, "grn:root/iam/user/u-1")},
			"with":          map[string]any{"id": other, "kind": "person", "deleted": true},
			"canSend":       false,
			"nextPageToken": "older",
		})
	})

	got, err := c.OrgConversation(t.Context(), "acme", other, "t1")

	require.NoError(t, err)
	assert.True(t, got.Deleted)
	assert.False(t, got.CanSend)
	assert.Equal(t, "older", got.Older)
	assert.Equal(t, []bool{true, false}, []bool{got.Messages[0].Mine, got.Messages[1].Mine})
	assert.Equal(t, []bool{false, true}, []bool{got.Messages[0].Outside, got.Messages[1].Outside})
	assert.Equal(t, []string{"GET /v1/orgs/acme/direct-messages?with=grn%3Aroot%2Fiam%2Fuser%2Fu-2&pageToken=t1"}, g.asked)
}

// Only an answer that says the message was not kept is a plain refusal:
// one that says nothing of it is told apart, to be sent again under the
// same request ID. No error carries the message's words.
func TestOrgSendMessage_TellsARefusalFromNoAnswer(t *testing.T) {
	const words = "the words of the message"
	draft := directmessage.Draft{Org: "acme", To: "grn:root/iam/user/u-2", RequestID: "r-1", Body: words}
	for name, of := range map[string]struct {
		answer func(w http.ResponseWriter)
		code   string
	}{
		"kept": {func(w http.ResponseWriter) {
			answerJSON(w, http.StatusCreated, map[string]any{"id": "m"})
		}, ""},
		"unavailable": {func(w http.ResponseWriter) {
			problem(w, http.StatusConflict, "message.recipient_unavailable", "refused")
		}, "message.recipient_unavailable"},
		"limit": {func(w http.ResponseWriter) {
			problem(w, http.StatusTooManyRequests, "message.limit", "refused")
		}, "message.limit"},
		"server failed": {func(w http.ResponseWriter) {
			problem(w, http.StatusBadGateway, "", "refused")
		}, "message.unsure"},
		"connection lost": {func(w http.ResponseWriter) {
			panic(http.ErrAbortHandler)
		}, "message.unsure"},
	} {
		t.Run(name, func(t *testing.T) {
			c, g := messagesClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) { of.answer(w) })

			err := c.OrgSendMessage(t.Context(), draft)

			require.NotEmpty(t, g.sent)
			assert.Equal(t, map[string]any{"to": draft.To, "requestId": "r-1", "body": words}, g.sent[0])
			if of.code == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			code, _, _ := errorx.CodeOf(err)
			assert.Equal(t, of.code, code)
			assert.NotContains(t, err.Error(), words)
		})
	}
}

// A refusal the server words its own way is told under a code the page
// has words for.
func TestOrgSendMessage_CodesARefusalThePageCanWord(t *testing.T) {
	for status, code := range map[int]string{
		http.StatusForbidden:  "message.forbidden",
		http.StatusBadRequest: "message.invalid",
	} {
		c, _ := messagesClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
			problem(w, status, "", "refused")
		})

		err := c.OrgSendMessage(t.Context(), directmessage.Draft{Org: "acme", RequestID: "r", Body: "b"})

		got, _, _ := errorx.CodeOf(err)
		assert.Equal(t, code, got)
	}
}

func TestOrgConversation_KnowsTheOthersMessagesByTheServersNameForThem(t *testing.T) {
	c, _ := messagesClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
		answerJSON(w, http.StatusOK, map[string]any{
			"with":    map[string]any{"id": "grn:root/iam/user/u-2", "kind": "person", "deleted": false},
			"canSend": true,
			"messages": []any{map[string]any{"id": "m", "from": "grn:root/iam/user/u-2", "body": "b",
				"createdAt": "2026-12-30T01:00:00Z", "outside": false}},
		})
	})

	got, err := c.OrgConversation(t.Context(), "acme", "asked-another-way", "")

	require.NoError(t, err)
	require.Len(t, got.Messages, 1)
	assert.False(t, got.Messages[0].Mine)
}

// A server that never answers holds no call for ever.
func TestDirectMessages_GiveUpOnAServerThatDoesNotAnswer(t *testing.T) {
	gone := make(chan struct{})
	t.Cleanup(func() { close(gone) })
	c, _ := messagesClient(t, func(_ http.ResponseWriter, r *http.Request, _ string) {
		select {
		case <-r.Context().Done():
		case <-gone:
		}
	})
	account.SetCallLimit(c, 200*time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	_, err := c.OrgRecipients(ctx, "")
	require.Error(t, err)
	_, err = c.OrgConversation(ctx, "acme", "grn:root/iam/user/u-2", "")
	require.Error(t, err)
	err = c.OrgSendMessage(ctx, directmessage.Draft{Org: "acme", RequestID: "r", Body: "b"})
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "message.unsure", code)
	assert.NoError(t, ctx.Err(), "the calls ended by their own limit")
}
