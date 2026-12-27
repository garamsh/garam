package accounts

import (
	"io"
	"os"
	"syscall"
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
	assert.False(t, said(Usage{Window: "year", Percent: percent(90)}), "a window that is not known")
	assert.True(t, said(Usage{Window: WindowWeek, Percent: percent(20)}))
	*now = now.Add(5 * time.Hour)
	assert.Equal(t, 20.0, *windows()[WindowWeek].Percent)
	assert.NotContains(t, windows(), WindowFiveHour)
	*now = now.Add(7 * 24 * time.Hour)
	assert.Empty(t, windows(), "one whose reset was not named holds no longer than its window")

	_, err := s.Used("claude-code", "nobody", nil)
	assert.ErrorIs(t, err, ErrNotFound)
}

// A Bot may have its engine say any reset, and any window.
func TestUsed_HoldsNoLimitPastItsWindow(t *testing.T) {
	s, now := aPlace(t)
	never := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	_, err := s.Used("claude-code", DefaultID, []Usage{
		{Window: WindowFiveHour, Limited: true, ResetsAt: &never, AsOf: *now},
		{Window: WindowWeek, Limited: true, ResetsAt: &never, AsOf: *now},
		{Window: WindowMonth, Limited: true, ResetsAt: &never, AsOf: *now},
	})
	require.NoError(t, err)
	for _, want := range []struct {
		after time.Duration
		held  int
	}{{5*time.Hour - time.Second, 3}, {5 * time.Hour, 2}, {UnnamedWindow, 1}, {30 * 24 * time.Hour, 0}} {
		later := now.Add(want.after)
		s.now = func() time.Time { return later }
		list, err := s.List("claude-code")
		require.NoError(t, err)
		require.Len(t, list[0].Usage, want.held, want.after)
		for _, u := range list[0].Usage {
			assert.Equal(t, now.Add(WindowLength(u.Window)), *u.ResetsAt)
		}
	}
}

func TestKeepUsage_WritesWhatIsNewAloneAndAStoreOpenedAgainKnowsIt(t *testing.T) {
	s, now := aPlace(t)
	used := func(percent float64) {
		t.Helper()
		_, err := s.Used("claude-code", DefaultID, []Usage{{Window: WindowWeek, Percent: &percent, AsOf: *now}})
		require.NoError(t, err)
		require.NoError(t, s.KeepUsage("claude-code"))
	}
	used(10)
	require.FileExists(t, s.usagePath("claude-code"))
	again := Open(s.now).WithLogins(s.records, s.logins)
	list, err := again.List("claude-code")
	require.NoError(t, err)
	require.Len(t, list, 1, "the file is no account")
	require.Len(t, list[0].Usage, 1)

	require.NoError(t, os.Remove(s.usagePath("claude-code")))
	used(10)
	assert.NoFileExists(t, s.usagePath("claude-code"), "the same value is not written again")
	used(11)
	assert.FileExists(t, s.usagePath("claude-code"))

	require.NoError(t, os.Remove(s.usagePath("claude-code")))
	*now = now.Add(staleAfter)
	used(11)
	assert.NoFileExists(t, s.usagePath("claude-code"))
	*now = now.Add(time.Second)
	used(11)
	assert.FileExists(t, s.usagePath("claude-code"), "or a daemon started again takes it for older than it is")

	require.NoError(t, s.SignedIn("claude-code", DefaultID))
	list, err = Open(s.now).WithLogins(s.records, s.logins).List("claude-code")
	require.NoError(t, err)
	assert.Empty(t, list[0].Usage)
}

func TestKeepUsage_WritesAgainWhatWasSaidWhileItWrote(t *testing.T) {
	s, now := aPlace(t)
	used := func(percent float64) {
		t.Helper()
		_, err := s.Used("claude-code", DefaultID, []Usage{{Window: WindowWeek, Percent: &percent, AsOf: *now}})
		require.NoError(t, err)
	}
	used(10)
	require.NoError(t, s.KeepUsage("claude-code"))

	// The write waits at a pipe until it is read.
	pipe := s.usagePath("claude-code") + ".tmp"
	require.NoError(t, syscall.Mkfifo(pipe, 0o600))
	used(20)
	kept := make(chan error, 1)
	go func() { kept <- s.KeepUsage("claude-code") }()
	reader, err := os.Open(pipe)
	require.NoError(t, err)
	used(10)
	raw, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	require.NoError(t, <-kept)
	require.Contains(t, string(raw), "20")

	require.NoError(t, s.KeepUsage("claude-code"))
	file, err := os.Lstat(s.usagePath("claude-code"))
	require.NoError(t, err)
	require.True(t, file.Mode().IsRegular(), "it was not written again")
	list, err := Open(s.now).WithLogins(s.records, s.logins).List("claude-code")
	require.NoError(t, err)
	require.Len(t, list[0].Usage, 1)
	assert.Equal(t, 10.0, *list[0].Usage[0].Percent)
}

func TestSignedIn_EndsARestAndATaskThatRanDoesNot(t *testing.T) {
	s, now := aPlace(t)
	require.NoError(t, s.Rest("claude-code", DefaultID, now.Add(time.Hour)))
	state := func() State {
		list, err := s.List("claude-code")
		require.NoError(t, err)
		return list[0].State
	}
	require.NoError(t, s.Renewed("claude-code", DefaultID))
	assert.Equal(t, StateResting, state())
	require.NoError(t, s.SignedIn("claude-code", DefaultID))
	assert.Equal(t, StateReady, state())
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
