package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// commentAPI answers the comment routes as the API describes them, and
// records each request made of them.
type commentAPI struct {
	signIn shopAPI
	asked  []string
	// refusal, where set, is the status and reason every route answers.
	refusal int
	reason  string
}

func (c *commentAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	if strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path) {
		c.signIn.ServeHTTP(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	c.asked = append(c.asked, strings.TrimSpace(r.Method+" "+path+"?"+r.URL.RawQuery+" "+string(body)))
	comment := map[string]any{"id": "c1", "thread": "c1", "author": "grn:u", "name": "sam", "bot": false, "body": "hi", "at": placedAt}
	switch {
	case c.refusal != 0:
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(c.refusal)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "x", "status": c.refusal, "detail": "no", "reason": c.reason})
		return
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodPost:
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(comment)
	case http.MethodPatch:
		_ = json.NewEncoder(w).Encode(comment)
	default:
		_ = json.NewEncoder(w).Encode(map[string]any{
			"comments": []any{comment}, "version": 4, "revision": 9, "nextPageToken": "more",
			"threads": []any{map[string]any{"id": "c1", "first": comment, "count": 1, "lastAt": placedAt,
				"place": map[string]any{"quote": "pelican", "start": 4, "end": 11}}},
		})
	}
}

func (c *commentAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, client, srv)
	return client
}

func TestComments_AreAskedOfThePageTheyAreOn(t *testing.T) {
	pages := map[string]struct {
		on   document.CommentedPage
		path string
	}{
		"an organization's":  {document.CommentedPage{Space: "acme", Page: "p"}, "/v1/orgs/acme/cowork/nodes/p/comments"},
		"one shared with me": {document.CommentedPage{Share: "s1"}, "/v1/me/cowork/shared/s1/comments"},
		"my page's copy":     {document.CommentedPage{Page: "p"}, "/v1/me/cowork/copies/p/comments"},
	}
	for name, page := range pages {
		t.Run(name, func(t *testing.T) {
			api := &commentAPI{}
			c := api.client(t)
			at, version, resolved := 4, 3, true

			list, err := c.ListComments(t.Context(), page.on, document.CommentQuery{Resolved: true, After: "a"})
			require.NoError(t, err)
			_, err = c.AddComment(t.Context(), page.on, document.CommentDraft{Body: "hi", Place: &document.CommentPlaceDraft{
				Quote: "pelican", At: &at, Version: version,
			}})
			require.NoError(t, err)
			_, err = c.ChangeComment(t.Context(), page.on, "c1", document.CommentChange{Resolved: &resolved})
			require.NoError(t, err)
			require.NoError(t, c.DeleteComment(t.Context(), page.on, "c1"))

			require.Len(t, api.asked, 4)
			assert.Contains(t, api.asked[0], "GET "+page.path+"?")
			assert.Contains(t, api.asked[0], "pageToken=a")
			assert.Contains(t, api.asked[0], "resolved=true")
			assert.Equal(t, "POST "+page.path+
				`? {"body":"hi","place":{"at":4,"quote":"pelican","version":3}}`, api.asked[1])
			assert.Equal(t, "PATCH "+page.path+`/c1? {"resolved":true}`, api.asked[2])
			assert.Equal(t, "DELETE "+page.path+"/c1?", api.asked[3])
			assert.Equal(t, int64(9), list.Revision)
			assert.Equal(t, 4, list.Version)
			assert.Equal(t, "more", list.Next)
			require.Len(t, list.Threads, 1)
			assert.Equal(t, 4, *list.Threads[0].Place.Start)
		})
	}
}

func TestComments_ARefusalKeepsItsCode(t *testing.T) {
	api := &commentAPI{refusal: http.StatusConflict, reason: "cowork.thread_resolved"}
	c := api.client(t)

	_, err := c.AddComment(t.Context(), document.CommentedPage{Page: "p"}, document.CommentDraft{Body: "hi", Thread: "c1"})

	require.Error(t, err)
	assert.True(t, document.Coded(err, "cowork.thread_resolved"), "%v", err)
}

func TestDeleteSharedCopy_NamesTheCommentsKept(t *testing.T) {
	api := &commentAPI{}
	c := api.client(t)
	revision := int64(7)

	require.NoError(t, c.DeleteSharedCopy(t.Context(), "p", &revision))
	require.NoError(t, c.DeleteSharedCopy(t.Context(), "p", nil))

	assert.Equal(t, []string{"DELETE /v1/me/cowork/copies/p?commentsRevision=7", "DELETE /v1/me/cowork/copies/p?"}, api.asked)

	api.refusal, api.reason = http.StatusConflict, "cowork.copy_comments"
	require.ErrorIs(t, c.DeleteSharedCopy(t.Context(), "p", &revision), document.ErrCopyComments)
}
