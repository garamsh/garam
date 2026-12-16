package account_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMyOrgMail_ReadsTheMailEveryMemberWasSent(t *testing.T) {
	f := newFake()
	var limit string
	var cursor [2]string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "GET /v1/me/org-mail" {
			return false
		}
		limit = r.URL.Query().Get("limit")
		cursor = [2]string{r.URL.Query().Get("before"), r.URL.Query().Get("beforeId")}
		return answer(w, 200, map[string]any{"mail": []any{map[string]any{
			"id": "m1", "org": "grn:root/iam/org/acme", "orgName": "Acme", "sender": "grn:root/iam/user/sam",
			"senderName": "Sam", "subject": "Office closed", "body": "Closed on Friday.", "sentAt": "2026-12-13T09:00:00Z",
		}}})
	}
	c, _ := signedIn(t, f)

	mail, err := c.MyOrgMail(t.Context(), time.Time{}, "")
	require.NoError(t, err)
	require.Len(t, mail, 1)
	assert.Equal(t, "acme", mail[0].Organization)
	assert.Equal(t, "Acme", mail[0].OrganizationName)
	assert.Equal(t, "Sam", mail[0].SenderName)
	assert.Equal(t, "Office closed", mail[0].Subject)
	assert.Equal(t, "Closed on Friday.", mail[0].Body)
	assert.Equal(t, "100", limit)
	assert.Equal(t, [2]string{}, cursor)

	_, err = c.MyOrgMail(t.Context(), time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC), "m1")
	require.NoError(t, err)
	assert.Equal(t, [2]string{"2026-12-13T09:00:00Z", "m1"}, cursor)
}

func TestMyOrgMail_AnswersARefusal(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		return path == "/v1/me/org-mail" && answer(w, 503, map[string]any{"error": "down"})
	}
	c, _ := signedIn(t, f)
	_, err := c.MyOrgMail(t.Context(), time.Time{}, "")
	require.Error(t, err)
}
