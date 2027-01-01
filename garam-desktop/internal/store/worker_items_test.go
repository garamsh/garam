package store_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// A grant that goes takes the switch of that bot for that item of that
// kind, and no other: one that went with it would read as on.
func TestWorkerItems_ARevokedGrantTakesItsOwnSwitchAlone(t *testing.T) {
	all := []string{
		"ann connection x", "ann connector x", "ann secret x", "ann secret y", "bob secret x",
	}
	for name, tc := range map[string]struct{ action, went string }{
		"a secret":    {"secret.use", "ann secret x"},
		"a connector": {"tool.call", "ann connector x"},
		"another act": {"mail.send", ""},
	} {
		t.Run(name, func(t *testing.T) {
			db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			for _, bot := range []string{"ann", "bob"} {
				_, err = db.ExecContext(t.Context(),
					`INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, '')`, bot, bot)
				require.NoError(t, err)
			}
			for _, item := range all {
				f := strings.Fields(item)
				_, err = db.ExecContext(t.Context(),
					`INSERT INTO bot_worker_items (bot, kind, item) VALUES (?, ?, ?)`, f[0], f[1], f[2])
				require.NoError(t, err)
			}
			_, err = db.ExecContext(t.Context(),
				`INSERT INTO grants (principal, action, resource) VALUES ('ann', ?, 'x')`, tc.action)
			require.NoError(t, err)

			_, err = db.ExecContext(t.Context(), `DELETE FROM grants`)
			require.NoError(t, err)

			rows, err := db.QueryContext(t.Context(),
				`SELECT bot || ' ' || kind || ' ' || item FROM bot_worker_items ORDER BY 1`)
			require.NoError(t, err)
			defer func() { _ = rows.Close() }()
			kept := []string{}
			for rows.Next() {
				var item string
				require.NoError(t, rows.Scan(&item))
				kept = append(kept, item)
			}
			require.NoError(t, rows.Err())
			assert.Equal(t, slices.DeleteFunc(slices.Clone(all), func(s string) bool { return s == tc.went }), kept)
		})
	}
}
