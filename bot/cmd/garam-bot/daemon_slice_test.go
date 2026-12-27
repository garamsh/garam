package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keeping are the limits of a 32 GiB PC that keeps the owner's number in file.
func (m fakeManager) keeping(t *testing.T, file string) *pcLimits {
	t.Helper()
	limits, err := limitsOf(t.Context(), limitsStart, testRunners, m.cgroups, 32*testGiB, 12, limitSettings{file: file}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	return limits
}

// standing stands the Bots under the slice, which holds them to limit and
// which they use used of.
func (m fakeManager) standing(t *testing.T, limit, used uint64) {
	t.Helper()
	writeTree(t, m.dir, map[string]string{"slicegroup": "/bots\n"})
	writeTree(t, m.cgroups, map[string]string{
		"bots/memory.max":     strconv.FormatUint(limit, 10) + "\n",
		"bots/memory.current": strconv.FormatUint(used, 10) + "\n",
	})
}

func (m fakeManager) last(t *testing.T) string {
	t.Helper()
	set := m.set(t)

	return set[len(set)-1]
}

func TestSetBotsMemory_IsFollowedAtOnceAndKept_PLACE4(t *testing.T) {
	m := newFakeManager(t)
	file := filepath.Join(t.TempDir(), memoryFile)
	limits := m.keeping(t, file)

	require.NoError(t, limits.SetBotsMemory(t.Context(), 4*testGiB))

	assert.Equal(t, sliceCeiling(4*testGiB), m.last(t))
	assert.Equal(t, 4*testGiB, limits.current().All)
	assert.Equal(t, 4*testGiB, limits.current().Bot.Memory, "no ceiling passes that of all bots")
	assert.Equal(t, 4*testGiB, limits.BotsMemory().LimitBytes)
	assert.Equal(t, 16*testGiB, limits.BotsMemory().DefaultBytes)

	again := m.keeping(t, file)
	assert.Equal(t, 4*testGiB, again.current().All, "a restart keeps it")

	require.NoError(t, again.SetBotsMemory(t.Context(), 0))
	assert.Equal(t, 16*testGiB, again.current().All)
	assert.NoFileExists(t, file)
}

func TestSetBotsMemory_RaisesACeilingThatStands(t *testing.T) {
	m := newFakeManager(t)
	m.standing(t, 16*testGiB, testGiB)
	limits := m.keeping(t, "")

	require.NoError(t, limits.SetBotsMemory(t.Context(), 24*testGiB))

	assert.Equal(t, sliceCeiling(24*testGiB), m.last(t))
}

func TestSetBotsMemory_OneBelowTheUseTakesHoldAsTheUseFalls(t *testing.T) {
	m := newFakeManager(t)
	m.standing(t, 16*testGiB, 10*testGiB)
	limits := m.keeping(t, "")

	require.NoError(t, limits.SetBotsMemory(t.Context(), 4*testGiB))
	assert.Equal(t, sliceCeiling(10*testGiB+sliceMargin), m.last(t))

	m.standing(t, 10*testGiB+sliceMargin, 2*testGiB)
	require.NoError(t, limits.holdSlice(t.Context()))
	assert.Equal(t, sliceCeiling(4*testGiB), m.last(t))
}

func TestSetBotsMemory_OneTheManagerRefusesChangesNothing(t *testing.T) {
	m := newFakeManager(t)
	file := filepath.Join(t.TempDir(), memoryFile)
	limits := m.keeping(t, file)
	writeTree(t, m.dir, map[string]string{"refuse": ""})

	err := limits.SetBotsMemory(t.Context(), 4*testGiB)

	assert.ErrorContains(t, err, "Refused.")
	assert.Equal(t, 16*testGiB, limits.current().All)
	assert.NoFileExists(t, file)
}

func TestLimitsOf_ANumberKeptOutsideThisPCsBoundsIsBroughtWithin(t *testing.T) {
	file := filepath.Join(t.TempDir(), memoryFile)
	require.NoError(t, os.WriteFile(file, []byte(strconv.FormatUint(64*testGiB, 10)+"\n"), 0o600))

	assert.Equal(t, 32*testGiB, newFakeManager(t).keeping(t, file).current().All)
}

func TestSlicedUnder_OnlyASlicesNameIsFollowed(t *testing.T) {
	log := slog.New(slog.DiscardHandler)

	assert.Equal(t, "work-garambots.slice", slicedUnder("work.slice", log))
	assert.Equal(t, "app-heavy-garambots.slice", slicedUnder("app-heavy.slice", log))
	for _, name := range []string{"", botsSlice, "work", "work.service", "-.slice", "a--b.slice", "-a.slice", "a-.slice", "a/b.slice", "a\nb.slice", strings.Repeat("a", 250) + ".slice"} {
		assert.Equal(t, botsSlice, slicedUnder(name, log), "%q", name)
	}
}

func TestPlaceUnder_PutsTheUnitsUnderTheSliceAndBack(t *testing.T) {
	m := newFakeManager(t)
	runtime := t.TempDir()
	dropIn := filepath.Join(runtime, "systemd", "user", testRunners+".d", "50-garam-slice.conf")
	reloads := func() int {
		raw, err := os.ReadFile(filepath.Join(m.dir, "asked"))
		if err != nil {
			return 0
		}

		return strings.Count(string(raw), "daemon-reload")
	}

	require.NoError(t, placeUnder(t.Context(), runtime, testRunners, botsSlice))
	assert.Equal(t, 0, reloads(), "nothing to undo")

	require.NoError(t, placeUnder(t.Context(), runtime, testRunners, "work-garambots.slice"))
	require.NoError(t, placeUnder(t.Context(), runtime, testRunners, "work-garambots.slice"))
	content, err := os.ReadFile(dropIn) //nolint:gosec // the test's own file
	require.NoError(t, err)
	assert.Equal(t, "[Service]\nSlice=work-garambots.slice\n", string(content))
	assert.Equal(t, 1, reloads(), "read again only where it changed")

	require.NoError(t, placeUnder(t.Context(), runtime, testRunners, botsSlice))
	assert.NoFileExists(t, dropIn)
	assert.Equal(t, 2, reloads())
}

func TestLimitsOf_UnderANamedSliceSetsTheBotsOwnAndNothingOfThat(t *testing.T) {
	m := newFakeManager(t)
	writeTree(t, m.dir, map[string]string{"slice": "work-garambots.slice\n"})

	limits, err := limitsOf(t.Context(), limitsStart, testRunners, m.cgroups, 32*testGiB, 12,
		limitSettings{slice: "work.slice", runtime: t.TempDir()}, slog.New(slog.DiscardHandler))

	require.NoError(t, err)
	require.NotNil(t, limits.BotsMemory())
	assert.Equal(t, []string{"work-garambots.slice MemoryMax=17179869184 MemorySwapMax=0 CPUWeight=30"}, m.set(t))
}

// Bots that fill the ceiling are lowered to it and no higher.
func TestSetBotsMemory_ALowerOneRaisesNoCeilingThatIsFull(t *testing.T) {
	m := newFakeManager(t)
	m.standing(t, 10*testGiB, 10*testGiB)
	limits := m.keeping(t, "")

	require.NoError(t, limits.SetBotsMemory(t.Context(), 4*testGiB))

	assert.Equal(t, sliceCeiling(10*testGiB), m.last(t))
}
