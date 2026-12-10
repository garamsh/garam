package permission_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func TestSettings_AreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	h := seeded(t, path)

	s, err := h.permission.Settings(t.Context())
	require.NoError(t, err)
	assert.Equal(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 32}, s)
	changed := permission.Settings{MailsPerHour: 1, WakeDepth: 2, Wakes: 3}
	require.NoError(t, h.permission.SetSettings(t.Context(), changed))
	require.ErrorIs(t, h.permission.SetSettings(t.Context(), permission.Settings{Wakes: -1}), permission.ErrLimit)

	s, err = open(t, path).permission.Settings(t.Context())
	require.NoError(t, err)
	assert.Equal(t, changed, s)
}
