package account_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// keeper acts as the bot keeper of acme.
type keeper struct{}

func (keeper) Acting(context.Context, string) (registeredbot.Acting, error) {
	return registeredbot.Acting{Organization: "acme", Slug: "keeper"}, nil
}

// TestBotCowork_CallsTheOrganizationsCoworkAsTheBot holds that each
// call presents the bot's delegated token for the read or the write its
// route is, reaches its own memory by its slug, and names the bot by its
// GRN.
func TestBotCowork_CallsTheOrganizationsCoworkAsTheBot(t *testing.T) {
	var seen []string
	client, garam := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
		seen = append(seen, r.Method+" "+path+"?"+r.URL.RawQuery)
		switch {
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(node("m", ".memory/keeper/Owner", ".memory/keeper", "Owner", "page"))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"nodes": []any{node("b", "Plans/Notes", "Plans", "Notes", "page")}})
		}
	})
	c := account.RegisteredBots{Client: client}.Cowork(keeper{})

	self, err := c.Self(t.Context(), "keeper")
	require.NoError(t, err)
	assert.Equal(t, "grn:acme/iam/bot/keeper", self)
	found, err := c.Search(t.Context(), "keeper", "Plans", "notes")
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "Plans/Notes", found[0].Path)
	back, err := c.Backlinks(t.Context(), "keeper", "a")
	require.NoError(t, err)
	assert.Len(t, back, 1)
	kept, err := c.Remember(t.Context(), "keeper", document.NodeDraft{Name: "Owner"})
	require.NoError(t, err)
	assert.Equal(t, ".memory/keeper/Owner", kept.Path)
	require.NoError(t, c.Forget(t.Context(), "keeper", "m"))

	assert.Equal(t, []string{
		"GET /v1/orgs/acme/cowork/search?q=notes&under=Plans",
		"GET /v1/orgs/acme/cowork/nodes/a/backlinks?",
		"POST /v1/orgs/acme/cowork/memory/keeper?",
		"DELETE /v1/orgs/acme/cowork/memory/keeper/m?",
	}, seen)
	assertScopes(t, garam, map[string]string{
		"GET /v1/orgs/acme/cowork/search":             "iam:document.read",
		"GET /v1/orgs/acme/cowork/nodes/a/backlinks":  "iam:document.read",
		"POST /v1/orgs/acme/cowork/memory/keeper":     "iam:document.write",
		"DELETE /v1/orgs/acme/cowork/memory/keeper/m": "iam:document.write",
	})
}
