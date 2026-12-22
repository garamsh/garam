package bot_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/bot"
)

func TestMessageRecords_RunsNameEachTaskAMessageMayHaveHad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ada")
	records := bot.NewMessageRecords(dir)
	runs, err := records.Runs()
	require.NoError(t, err)
	assert.Empty(t, runs)

	require.NoError(t, records.Create("m1", time.Now()))
	require.NoError(t, records.Create("m2", time.Now()))
	require.NoError(t, records.Ask("m2", "limit"))
	require.NoError(t, records.Answer("m2", bot.RetryRun, []string{"default", "second"}))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "m3.json"), []byte("{"), 0o600))
	runs, err = records.Runs()
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"m1", "retry1.m1", "m2", "retry1.m2", "retry2.m2", "retry3.m2", "m3", "retry1.m3"}, runs)
}
