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
)

type menuAPI struct {
	coworkAPI
	// old is a server from before the move's preview.
	old bool
	// The bodies the preferences and the move were asked with.
	patched, moved string
}

func (m *menuAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body := func() string {
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	say := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	prefs := map[string]any{"cowork": map[string]any{
		"acme":  map[string]any{"order": []string{"b", "a"}, "favorites": []string{}},
		"other": map[string]any{"hidden": []string{"x"}},
	}}
	path := strings.TrimPrefix(r.URL.Path, "/api")
	switch {
	case path == "/v1/me/preferences" && r.Method == http.MethodGet:
		say(prefs)
	case path == "/v1/me/preferences":
		m.patched = body()
		say(prefs)
	case path == "/v1/orgs/acme/cowork/pages/a/move/preview" && !m.old:
		say(map[string]any{"changesAccess": true, "stamp": "s-1"})
	case path == "/v1/orgs/acme/cowork/pages/a/move/preview":
		w.WriteHeader(http.StatusNotFound)
	case path == "/v1/orgs/acme/cowork/pages/a/move":
		m.moved = body()
		say(orgPage("a", "", "Plans"))
	default:
		m.coworkAPI.ServeHTTP(w, r)
	}
}

func (m *menuAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, client, srv)
	return client
}

func TestOrgMenu_ReadsTheOrganizationsAlone(t *testing.T) {
	menu, err := (&menuAPI{}).client(t).OrgMenu(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []string{"b", "a"}, menu.Order)
	assert.Empty(t, menu.Hidden)
	require.NotNil(t, menu.Favorites, "an empty list of one's own is not none")
	assert.Empty(t, *menu.Favorites)
}

func TestOrgChangeMenu_SendsTheListsNamedAlone(t *testing.T) {
	api := &menuAPI{}

	_, err := api.client(t).OrgChangeMenu(t.Context(), "acme", document.CoworkMenuPatch{Hidden: &[]string{}})

	require.NoError(t, err)
	assert.JSONEq(t, `{"cowork":{"acme":{"hidden":[]}}}`, api.patched)
}

func TestOrgPreviewMove_SaysWhatTheServerSays(t *testing.T) {
	effect, err := (&menuAPI{}).client(t).OrgPreviewMove(t.Context(), "acme", "a", "b", "")

	require.NoError(t, err)
	assert.Equal(t, document.CoworkMoveEffect{ChangesAccess: true, Stamp: "s-1"}, effect)
}

func TestOrgPreviewMove_AnOlderServerCannotSay(t *testing.T) {
	effect, err := (&menuAPI{old: true}).client(t).OrgPreviewMove(t.Context(), "acme", "a", "b", "")

	require.NoError(t, err)
	assert.Equal(t, document.CoworkMoveEffect{Unknown: true}, effect)
}

func TestOrgMovePage_SendsTheStampAgreedTo(t *testing.T) {
	api := &menuAPI{}

	_, err := api.client(t).OrgMovePage(t.Context(), "acme", "a", "b", "", "s-1")

	require.NoError(t, err)
	assert.JSONEq(t, `{"parent":"b","confirmed":"s-1"}`, api.moved)
}
