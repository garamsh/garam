package account_test

import (
	"net/http"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/document"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMyOrgMail_ReadsTheMailEveryMemberWasSent(t *testing.T) {
	f := newFake()
	var asked []string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "GET /v1/me/org-mail" {
			return false
		}
		asked = append(asked, r.URL.RawQuery)
		return answer(w, 200, map[string]any{"nextPageToken": "t1", "mail": []any{map[string]any{
			"id": "m1", "org": "grn:root/iam/org/acme", "orgName": "Acme", "sender": "grn:root/iam/user/sam",
			"senderName": "Sam", "subject": "Office closed", "body": "Closed on Friday.", "sentAt": "2026-12-13T09:00:00Z",
		}}})
	}
	c, _ := signedIn(t, f)

	page, err := c.MyOrgMail(t.Context(), "", "")
	require.NoError(t, err)
	require.Len(t, page.Mail, 1)
	mail := page.Mail
	assert.Equal(t, "acme", mail[0].Organization)
	assert.Equal(t, "Acme", mail[0].OrganizationName)
	assert.Equal(t, "Sam", mail[0].SenderName)
	assert.Equal(t, "Office closed", mail[0].Subject)
	assert.Equal(t, "Closed on Friday.", mail[0].Body)
	assert.Equal(t, "t1", page.NextPageToken)

	_, err = c.MyOrgMail(t.Context(), "", "t1")
	require.NoError(t, err)
	assert.Equal(t, []string{"", "pageToken=t1"}, asked, "the newest page asks no token, the next the one answered")
}

func TestMyOrgMail_AnswersARefusal(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		return path == "/v1/me/org-mail" && answer(w, 503, map[string]any{"error": "down"})
	}
	c, _ := signedIn(t, f)
	_, err := c.MyOrgMail(t.Context(), "", "")
	require.Error(t, err)
}

func TestMyOrgMail_ReadsOneOrganizationAlone(t *testing.T) {
	f := newFake()
	var asked []string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if path != "/v1/me/org-mail" {
			return false
		}
		asked = append(asked, r.URL.RawQuery)
		send(w, map[string]any{"mail": []any{}})
		return true
	}
	c, _ := signedIn(t, f)

	_, err := c.MyOrgMail(t.Context(), "acme", "")
	require.NoError(t, err)
	_, err = c.MyOrgMail(t.Context(), "", "")
	require.NoError(t, err)

	assert.Equal(t, []string{"org=acme", ""}, asked)
}

func TestMyOrgMail_SaysHowEachOrganizationWentWhereThePlatformDoes(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, _ *http.Request, path string) bool {
		if path != "/v1/me/org-mail" {
			return false
		}
		send(w, map[string]any{"mail": []any{}, "orgs": []map[string]any{
			{"org": "acme", "name": "Acme", "state": "unavailable"},
		}})
		return true
	}
	c, _ := signedIn(t, f)

	page, err := c.MyOrgMail(t.Context(), "", "")

	require.NoError(t, err)
	assert.Equal(t, []document.OrgRead{{Org: "acme", Name: "Acme", State: "unavailable"}}, page.Orgs)
}
