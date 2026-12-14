package app_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// usageLog is an event log of pages each after the cursor that keys it,
// which answers ErrCursorExpired for the cursors in expired.
type usageLog struct {
	pages   map[string]mvmd.EventPage
	expired map[string]bool
	asked   []string
}

func (l *usageLog) Read(_ context.Context, since string) (mvmd.EventPage, error) {
	l.asked = append(l.asked, since)
	if l.expired[since] {
		return mvmd.EventPage{Cursor: since}, mvmd.ErrCursorExpired
	}
	if page, ok := l.pages[since]; ok {
		return page, nil
	}
	return mvmd.EventPage{Cursor: since}, nil
}

func used(binding string, requests int64) secret.UsageEvent {
	return secret.UsageEvent{Binding: binding, Model: "claude-opus", At: time.Unix(0, 0).UTC(), Requests: requests}
}

// A step reads page after page into the ledger, and the next step
// starts after the last cursor, so no event is counted twice.
func TestLLMUsage_ReadsEachEventOnce(t *testing.T) {
	log := &usageLog{pages: map[string]mvmd.EventPage{
		"":   {Cursor: "c1", More: true, Events: []secret.UsageEvent{used("g1", 2)}},
		"c1": {Cursor: "c2", More: true, Events: []secret.UsageEvent{used("g1", 3)}},
	}}
	ledger := secret.NewLedger()
	usage := app.NewLLMUsage(log, ledger, slog.Default())

	require.NoError(t, usage.Step(t.Context()))
	require.NoError(t, usage.Step(t.Context()))
	assert.Equal(t, []string{"", "c1", "c2", "c2"}, log.asked)
	require.Len(t, ledger.Of("g1"), 1)
	assert.Equal(t, int64(5), ledger.Of("g1")[0].Requests)
}

// Where the log no longer keeps the cursor, the ledger forgets every
// count and reads the log again from its start.
func TestLLMUsage_ReadsTheLogAgainWhereTheCursorExpired(t *testing.T) {
	log := &usageLog{pages: map[string]mvmd.EventPage{
		"": {Cursor: "c1", More: true, Events: []secret.UsageEvent{used("g1", 2)}},
	}}
	ledger := secret.NewLedger()
	usage := app.NewLLMUsage(log, ledger, slog.Default())
	require.NoError(t, usage.Step(t.Context()))

	log.expired = map[string]bool{"c1": true}
	log.pages[""] = mvmd.EventPage{Cursor: "c9", More: true, Events: []secret.UsageEvent{used("g1", 7)}}
	require.NoError(t, usage.Step(t.Context()))
	require.Len(t, ledger.Of("g1"), 1)
	assert.Equal(t, int64(7), ledger.Of("g1")[0].Requests, "the counts of the log as it is now")
}
