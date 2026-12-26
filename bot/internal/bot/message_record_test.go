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

func TestMessageRecordsKeepTheFirstStartOfAMessageAndNoneOfADoneOrStrayOne(t *testing.T) {
	records := bot.NewMessageRecords(filepath.Join(t.TempDir(), "mira"))
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	later := at.Add(time.Minute)
	require.NoError(t, records.Create("one", at))
	require.NoError(t, records.Start("one", later))
	require.NoError(t, records.Start("one", later.Add(time.Hour)))
	got, err := records.Get("one")
	require.NoError(t, err)
	assert.Equal(t, bot.MessageRecord{ID: "one", GivenAt: at, StartedAt: &later}, got)

	require.NoError(t, records.Create("two", at))
	require.NoError(t, records.Finish("two", agent.OutcomeCompleted, "x", at))
	require.NoError(t, records.Start("two", later))
	got, err = records.Get("two")
	require.NoError(t, err)
	assert.Nil(t, got.StartedAt, "a done message starts no more")

	require.NoError(t, records.Start("stray", later))
	_, err = records.Get("stray")
	assert.ErrorIs(t, err, bot.ErrNoMessage)
}

func TestMessageRecords_AMessageThatGoesTakesItsStepsAndTheStopAskedOfIt(t *testing.T) {
	for name, gone := range map[string]func(*bot.MessageRecords) error{
		"taken":   func(r *bot.MessageRecords) error { return r.Take("m-1") },
		"removed": func(r *bot.MessageRecords) error { return r.Remove("m-1") },
	} {
		t.Run(name, func(t *testing.T) {
			records := bot.NewMessageRecords(t.TempDir())
			require.NoError(t, records.Create("m-1", time.Now()))
			require.NoError(t, records.KeepSteps("m-1", []byte("{}")))
			require.NoError(t, records.AskStop("m-1"))

			require.NoError(t, gone(records))

			steps, err := records.WithSteps()
			require.NoError(t, err)
			assert.Empty(t, steps)
			stops, err := records.StopsAsked()
			require.NoError(t, err)
			assert.Empty(t, stops)
		})
	}
}
