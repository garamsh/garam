package account_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// TestOwnersView_ReadsAsThePerson holds that what the owner is shown is
// asked for with their own session and with no token of the bot's, which
// garam refuses outside the bot's runs.
func TestOwnersView_ReadsAsThePerson(t *testing.T) {
	client, garam := botClient(t, func(w http.ResponseWriter, _ *http.Request, path string) {
		assert.Fail(t, "asked as the bot", path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	var asked []string
	garam.person = func(w http.ResponseWriter, r *http.Request, path string) {
		query, _ := url.QueryUnescape(r.URL.RawQuery)
		asked = append(asked, strings.TrimSuffix(path+"?"+query, "?"))
		w.Header().Set("Content-Type", "application/json")
		answer := map[string]any{"threads": []any{}, "version": 1, "revision": 1}
		switch {
		case strings.Contains(path, "contacts"):
			answer = map[string]any{"entries": []any{map[string]any{
				"id": "grn:kim", "contact": map[string]any{"grn": "grn:kim", "kind": "user", "name": "Kim"},
			}}}
		case !strings.Contains(path, "comments"):
			answer = map[string]any{"id": "p1", "name": "The plan", "kind": "page", "space": "organization",
				"createdAt": placedAt, "updatedAt": placedAt}
		}
		_ = json.NewEncoder(w).Encode(answer)
	}
	view := account.RegisteredBots{Client: client}.OwnersView(keeper{})

	title, err := view.Title(t.Context(), "mira", "p1")
	require.NoError(t, err)
	_, err = view.Comments(t.Context(), "mira", "p1", document.CommentQuery{Thread: "c1"})
	require.NoError(t, err)
	names, err := view.Names(t.Context(), "mira", []string{"grn:kim", "grn:gone"})
	require.NoError(t, err)

	assert.Equal(t, "The plan", title)
	assert.Equal(t, map[string]string{"grn:kim": "Kim"}, names)
	assert.Len(t, asked, 3)
	assert.Empty(t, garam.issuer.Exchanges)
}
