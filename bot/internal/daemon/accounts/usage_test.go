package accounts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsed_KeepsEachWindowAsItWasLastSaidUntilItBeginsAnew(t *testing.T) {
	s, now := aPlace(t)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	percent := func(v float64) *float64 { return &v }
	said := func(u ...Usage) bool {
		t.Helper()
		for i := range u {
			u[i].AsOf = *now
		}
		news, err := s.Used("claude-code", DefaultID, u)
		require.NoError(t, err)
		return news
	}
	windows := func() map[string]Usage {
		t.Helper()
		list, err := s.List("claude-code")
		require.NoError(t, err)
		out := map[string]Usage{}
		for _, u := range list[0].Usage {
			out[u.Window] = u
		}
		return out
	}

	assert.True(t, said(Usage{Window: WindowFiveHour, Percent: percent(10), ResetsAt: at(time.Hour)}))
	assert.True(t, said(Usage{Window: WindowWeek, Limited: true}))
	assert.Len(t, windows(), 2, "a window the engine did not name stays")
	assert.False(t, said(Usage{Window: WindowFiveHour}), "one named with no value leaves the earlier one")
	assert.True(t, said(Usage{Window: WindowWeek}), "and lifts a limit that was reached")
	assert.NotContains(t, windows(), WindowWeek)

	assert.False(t, said(Usage{Window: WindowWeek, Percent: percent(90), ResetsAt: at(-time.Minute)}), "a window that ended")
	assert.True(t, said(Usage{Window: WindowWeek, Percent: percent(20)}))
	*now = now.Add(5 * time.Hour)
	assert.Equal(t, 20.0, *windows()[WindowWeek].Percent)
	assert.NotContains(t, windows(), WindowFiveHour)
	*now = now.Add(7 * 24 * time.Hour)
	assert.Empty(t, windows(), "one whose reset was not named holds no longer than its window")

	_, err := s.Used("claude-code", "nobody", nil)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestSignedIn_ForgetsTheUsageAndATaskThatRanDoesNot(t *testing.T) {
	s, now := aPlace(t)
	_, err := s.Used("claude-code", DefaultID, []Usage{{Window: WindowWeek, Limited: true, AsOf: *now}})
	require.NoError(t, err)
	usage := func() []Usage {
		list, err := s.List("claude-code")
		require.NoError(t, err)
		return list[0].Usage
	}

	require.NoError(t, s.Renewed("claude-code", DefaultID))
	assert.Len(t, usage(), 1)
	require.NoError(t, s.SignedIn("claude-code", DefaultID))
	assert.Empty(t, usage())
}
