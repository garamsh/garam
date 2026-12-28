package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/pcmemory"
	"github.com/garamsh/garam/bot/internal/pctold"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

// tellPC writes the PC's memory to the file the environment names, to hold for left.
func tellPC(t *testing.T, left time.Duration, total, available uint64) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pc-memory")
	pctoldtest.Tell(t, file, fmt.Sprintf(`"total":%d,"available":%d`, total, available), left)
	t.Setenv(pcmemory.Variable, file)
}

// linuxHas is a file of this Linux's memory.
func linuxHas(t *testing.T, total, available uint64) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "meminfo")
	require.NoError(t, os.WriteFile(file, fmt.Appendf(nil, "MemTotal: %d kB\nMemAvailable: %d kB\n", total>>10, available>>10), 0o600))

	return file
}

// The rule that all Bots have at most half of the memory is the PC's, and
// never more than the Linux has.
func TestSizeOf_TakesThePCsMemoryAndNotTheLinuxs(t *testing.T) {
	for _, test := range []struct {
		name             string
		pc, linux        uint64
		all, least, most uint64
	}{
		{"macOS gives half and 1 GiB more", 16 * testGiB, 9 * testGiB, 8 * testGiB, testGiB, 9 * testGiB},
		{"the person's .wslconfig leaves less", 32 * testGiB, 4 * testGiB, 4 * testGiB, testGiB, 4 * testGiB},
	} {
		t.Run(test.name, func(t *testing.T) {
			tellPC(t, 20*time.Second, test.pc, test.pc/4)
			size, err := sizeOf(t.Context(), pcmemory.FromEnvironment(), linuxHas(t, test.linux, test.linux))
			require.NoError(t, err)
			m := newFakeManager(t)
			limits, err := limitsOf(t.Context(), limitsStart, testRunners, m.cgroups, size, limitSettings{}, slog.New(slog.DiscardHandler))
			require.NoError(t, err)

			assert.Equal(t, test.all, limits.current().All)
			_, most := limits.bounds()
			assert.Equal(t, test.most, most)
			assert.Equal(t, []string{sliceCeiling(test.all)}, m.set(t))
		})
	}
}

func TestSizeOf_IsTheLinuxsOwnWhereNoPCIsAround(t *testing.T) {
	size, err := sizeOf(t.Context(), pcmemory.Told{}, linuxHas(t, 32*testGiB, testGiB))
	require.NoError(t, err)
	assert.Equal(t, 32*testGiB, size.memory)
	assert.Equal(t, 32*testGiB, size.most)
}

func TestSizeOf_IsNoneWhereThePCDoesNotTell(t *testing.T) {
	tellPC(t, -time.Second, 16*testGiB, testGiB)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	_, err := sizeOf(ctx, pcmemory.FromEnvironment(), linuxHas(t, 9*testGiB, testGiB))
	require.ErrorIs(t, err, pctold.Err)
}

func TestPCLimits_HasLeftTheLessOfTheLinuxsAndThePCs(t *testing.T) {
	limits := &pcLimits{meminfo: linuxHas(t, 9*testGiB, 6*testGiB)}
	left := func() uint64 {
		limits.around = pcmemory.FromEnvironment()
		n, err := limits.available()
		require.NoError(t, err)
		return n
	}
	tellPC(t, 20*time.Second, 16*testGiB, 2*testGiB)
	assert.Equal(t, 2*testGiB, left())
	tellPC(t, 20*time.Second, 16*testGiB, 12*testGiB)
	assert.Equal(t, 6*testGiB, left())
	tellPC(t, -time.Second, 16*testGiB, 2*testGiB)
	assert.Equal(t, 6*testGiB, left(), "what was told before holds no more")
}

// In a Linux of garam's own no Bot starts that limits do not hold.
func TestLimitBots_StartsNoneWithoutLimitsWhereAPCIsAround(t *testing.T) {
	limited := func(t *testing.T) daemonConfig {
		t.Helper()
		m := newFakeManager(t)
		writeTree(t, m.dir, map[string]string{"delegate": "no\n"})
		cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
		cfg.options.Logger, cfg.options.StateDir = slog.New(slog.DiscardHandler), t.TempDir()
		cfg.sandbox.runnerUnit, cfg.sandbox.runnersDir = testRunners, t.TempDir()
		cfg, err := limitBots(t.Context(), cfg)
		require.NoError(t, err)
		return cfg
	}

	cfg := limited(t)
	assert.False(t, cfg.sandbox.limitsRequired, "control: a PC that runs its Bots itself runs them all the same")

	tellPC(t, 20*time.Second, 16*testGiB, 2*testGiB)
	linked, why, err := hostSandboxOf(limited(t))
	require.NoError(t, err)
	assert.False(t, linked)
	assert.Contains(t, why, "is not delegated")
}

func TestLimitsOf_IsNoneWhereAPCIsAroundAndTheBotsStandUnderAnotherSlice(t *testing.T) {
	tellPC(t, 20*time.Second, 16*testGiB, 2*testGiB)
	m := newFakeManager(t)
	writeTree(t, m.dir, map[string]string{"slice": "app.slice\n"})
	for _, around := range []pcmemory.Told{{}, pcmemory.FromEnvironment()} {
		size := pcSize{memory: 16 * testGiB, most: 9 * testGiB, cpus: 4, around: around}
		_, err := limitsOf(t.Context(), limitsStart, testRunners, m.cgroups, size, limitSettings{}, slog.New(slog.DiscardHandler))
		if !around.Set() {
			require.NoError(t, err, "control: each Bot has its own")
			continue
		}
		assert.Equal(t, v1alpha1.UnlimitedNotInBotsSlice, unlimitedReason(err))
	}
}

func TestLimitedStart_FailsWhereAUnitThatMustBeHeldIsNot(t *testing.T) {
	for _, must := range []bool{false, true} {
		start := limitedStart(
			func(context.Context, string) error { return nil },
			func(context.Context, string) error { return errors.New("refused") },
			must, slog.New(slog.DiscardHandler))
		assert.Equal(t, must, start(t.Context(), "0123") != nil)
	}
}

// What the Bots' and the browsers' units have to be held to reaches both.
func TestSandbox_IsToldThatLimitsAreRequired(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	cfg.options.Logger = slog.New(slog.DiscardHandler)
	cfg.sandbox.runnerUnit, cfg.sandbox.runnersDir = testRunners, t.TempDir()
	for _, required := range []bool{false, true} {
		m := newFakeManager(t)
		limits, err := m.limits(t)
		require.NoError(t, err)
		writeTree(t, m.dir, map[string]string{"refuse": "yes\n"})
		cfg.sandbox.limits, cfg.sandbox.limitsRequired = limits, required
		assert.Equal(t, required, hostSandboxConfig(cfg, "pc", false).LimitsRequired)
		assert.Equal(t, required, newBrowserLauncher(cfg).runners(nil).Start(t.Context(), "0123") != nil)
	}
}
