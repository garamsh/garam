package bot_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/bot"
)

func TestMessageRecords_ReadsATaskStartThatNamesNoModel(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".task-account"), []byte("m1\ndefault"), 0o600))

	got, ok, err := bot.NewMessageRecords(dir).TaskStarted("m1")

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, bot.TaskStart{Account: "default"}, got)
}
