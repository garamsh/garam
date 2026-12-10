package bot_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

func TestMessageRecordsKeepTheFirstEndOfAMessageGivenOnce(t *testing.T) {
	records := bot.NewMessageRecords(filepath.Join(t.TempDir(), "mira"))
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	require.NoError(t, records.Create("one", at))
	assert.ErrorIs(t, records.Create("one", at), bot.ErrMessageHeld)

	require.NoError(t, records.Finish("one", agent.OutcomeCompleted, "first", at))
	require.NoError(t, records.Finish("one", agent.OutcomeFailed, "second", at))
	got, err := records.Get("one")
	require.NoError(t, err)
	assert.Equal(t, bot.MessageRecord{ID: "one", Outcome: agent.OutcomeCompleted, Result: "first", GivenAt: at, DoneAt: &at}, got)

	require.NoError(t, records.Remove("one"))
	_, err = records.Get("one")
	assert.ErrorIs(t, err, bot.ErrNoMessage)
}

func TestMessageRecordsMakeNoRecordOfATaskNoOneGave(t *testing.T) {
	records := bot.NewMessageRecords(t.TempDir())
	require.NoError(t, records.Finish("stray", agent.OutcomeCompleted, "text", time.Now()))
	_, err := records.Get("stray")
	assert.ErrorIs(t, err, bot.ErrNoMessage)
}

func TestMessageRecordsCutAResultAtACharacter(t *testing.T) {
	records := bot.NewMessageRecords(t.TempDir())
	require.NoError(t, records.Create("long", time.Now()))
	require.NoError(t, records.Finish("long", agent.OutcomeCompleted, "a"+strings.Repeat("é", bot.MaxResult), time.Now()))
	got, err := records.Get("long")
	require.NoError(t, err)
	assert.Len(t, got.Result, bot.MaxResult-1, "the character that crosses the limit is dropped whole")
	assert.True(t, utf8.ValidString(got.Result))
}
