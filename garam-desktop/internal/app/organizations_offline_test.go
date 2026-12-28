package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	organizationsqlite "github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// A session whose access token lapsed while garam is out of reach is
// neither signed out nor another account's: the list stays, and so does
// its standing as read when a sign-out fails.
func TestOrganizations_KeepsTheListWhereGaramCannotBeReachedToRenewTheSession(t *testing.T) {
	issuer := issuertest.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api")
		if issuertest.Handles(path) {
			issuer.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if path == "/v1/me" {
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"grn": "grn:user:u-1", "nickname": "sam"}))
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"organizations": []any{
			map[string]any{"grn": "grn:root/iam/org/acme", "name": "Acme"},
		}}))
	}))
	defer srv.Close()
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	shownURL, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), shownURL.URL)
	require.NoError(t, err)
	require.NoError(t, client.FinishSignIn(t.Context()))
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	people := participantsqlite.New(db)
	require.NoError(t, people.Add(t.Context(),
		participant.Participant{ID: participant.OwnerID, Kind: participant.KindPerson, Name: "Ada"}))
	organizations := organization.NewService(organizationsqlite.New(db), people,
		app.AccountOrganizations{Client: client}, time.Now)
	service := app.NewOrganizationService(organizations, &forgetting{}, &ending{})
	_, listed := shown(t, service)
	require.Equal(t, []string{"acme"}, listed)

	lapse(t, path)
	srv.Close()
	o, err := service.Overview(t.Context())

	require.NoError(t, err)
	assert.True(t, o.SignedIn)
	assert.True(t, o.Unread)
	assert.Len(t, o.Joined, 1)

	accounts := app.WithOrganizationList(
		app.NewAccountService(client, app.NewNotifyGate(nil, nil), nil, &forgetting{}), organizations)
	require.NoError(t, os.Chmod(path, 0o000))
	_, err = accounts.SignOut(t.Context())
	require.Error(t, err)
	require.NoError(t, os.Chmod(path, 0o600))
	_, listed = shown(t, service)
	assert.Equal(t, []string{"acme"}, listed)
}

// lapse makes every access token kept at path one that has expired.
func lapse(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var file session.File
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Endpoints)
	for _, e := range file.Endpoints {
		e.AccessExpiresAt = time.Now().Add(-time.Hour)
	}
	raw, err = json.Marshal(file)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o600))
}
