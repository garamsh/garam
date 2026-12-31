package permission_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestSettings_AreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	h := seeded(t, path)

	s, err := h.permission.Settings(t.Context())
	require.NoError(t, err)
	assert.Equal(t, permission.Settings{MailsPerHour: 30, WakeDepth: 8, Wakes: 32}, s)
	changed := permission.Settings{MailsPerHour: 1, WakeDepth: 2, Wakes: 3}
	require.NoError(t, h.permission.SetSettings(t.Context(), changed))
	require.ErrorIs(t, h.permission.SetSettings(t.Context(), permission.Settings{Wakes: -1}), permission.ErrLimit)

	s, err = open(t, path).permission.Settings(t.Context())
	require.NoError(t, err)
	assert.Equal(t, changed, s)
}

func TestSetAsks_IsRefusedForABotNotKnownToRunIsolated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	h := seeded(t, path)
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	grant := permission.Grant{Principal: "ann", Action: permission.ActionToolCall, Resource: "files"}

	for _, tc := range []struct {
		name      string
		on, known bool
		want      error
	}{
		{name: "without isolation", on: false, known: true, want: permission.ErrNoValue},
		{name: "not known", on: false, known: false, want: permission.ErrNoValue},
		{name: "isolated", on: true, known: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := permission.NewService(sqlite.New(db), h.participants, h.history, time.Now,
				permission.WithIsolation(func(context.Context, string) (bool, bool) { return tc.on, tc.known }))
			require.NoError(t, service.Grant(t.Context(), grant))

			err := service.SetAsks(t.Context(), grant, true)

			require.ErrorIs(t, err, tc.want)
			asking, err := service.Asking(t.Context(), grant.Action, grant.Resource)
			require.NoError(t, err)
			assert.Equal(t, tc.want == nil, len(asking) == 1)
		})
	}
}
