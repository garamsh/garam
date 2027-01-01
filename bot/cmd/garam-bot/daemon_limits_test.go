package main

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

const (
	testGiB     uint64 = 1 << 30
	testRunners        = "garam-bot-runner@.service"
	testSlice          = "garam-bots.slice"
)

// testPC is a PC that runs its Bots itself.
var testPC = pcSize{memory: 32 * testGiB, most: 32 * testGiB, cpus: 12}

// fakeManager is a service manager that is a script: what it is asked is
// kept, and what it answers is the files of its folder. Its control groups
// are a tree of the test's.
type fakeManager struct{ dir, cgroups string }

func newFakeManager(t *testing.T) fakeManager {
	t.Helper()
	m := fakeManager{dir: t.TempDir(), cgroups: t.TempDir()}
	script := `#!/bin/sh
cd ` + m.dir + `
echo "$*" >> asked
case "$*" in
*Delegate*) cat delegate ;;
*=Slice*) cat slice ;;
*ControlGroup*` + testSlice + `) cat slicegroup ;;
*ControlGroup*) echo /manager ;;
*set-property*) if [ -f refuse ]; then echo 'Refused.' >&2; exit 1; fi ;;
esac
`
	writeTree(t, m.dir, map[string]string{"delegate": "yes\n", "slice": testSlice + "\n", "slicegroup": "\n"})
	require.NoError(t, os.WriteFile(filepath.Join(m.dir, "systemctl"), []byte(script), 0o700)) //nolint:gosec // it is run
	writeTree(t, m.cgroups, map[string]string{"manager/cgroup.controllers": "cpu memory pids\n"})
	t.Setenv("PATH", m.dir+":"+os.Getenv("PATH"))

	return m
}

func (m fakeManager) limits(t *testing.T) (*pcLimits, error) {
	t.Helper()

	return limitsOf(t.Context(), limitsStart, testRunners, m.cgroups, testPC, limitSettings{}, slog.New(slog.DiscardHandler))
}

// set are the properties set so far, one call to a line.
func (m fakeManager) set(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(m.dir, "asked"))
	require.NoError(t, err)
	var set []string
	for line := range strings.Lines(string(raw)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "--user set-property --runtime -- "); ok {
			set = append(set, rest)
		}
	}

	return set
}

func sliceCeiling(memory uint64) string {
	return testSlice + " MemoryMax=" + strconv.FormatUint(memory, 10) + " MemorySwapMax=0 CPUWeight=30"
}

func TestLimitsOf_SetsTheSliceAndEachUnit(t *testing.T) {
	m := newFakeManager(t)

	limits, err := m.limits(t)
	require.NoError(t, err)
	require.NoError(t, limits.holdUnit(t.Context(), "0123", hostworkspace.Bound{Memory: 8 * testGiB, CPUs: 4}))
	require.NoError(t, limits.holdBrowser(t.Context(), "4567"))
	require.NoError(t, limits.holdUnit(t.Context(), "89ab", hostworkspace.Bound{Memory: 8 * testGiB, CPUs: 4, Weight: 50}))

	assert.Equal(t, []string{
		sliceCeiling(16 * testGiB),
		"garam-bot-runner@0123.service MemoryMax=8589934592 MemorySwapMax=0 CPUQuota=400%",
		"garam-bot-runner@4567.service MemoryMax=2147483648 MemorySwapMax=0",
		"garam-bot-runner@89ab.service MemoryMax=8589934592 MemorySwapMax=0 CPUQuota=400% CPUWeight=50",
	}, m.set(t))
}

func TestLimitsOf_SaysWhyThisPCDoesNotLetThemBeSet(t *testing.T) {
	for _, test := range []struct {
		name  string
		files map[string]string
		cpu   string
		why   string
		// reason is what the API names why by.
		reason string
	}{
		{name: "no delegated unit", files: map[string]string{"delegate": "no\n"}, why: "is not delegated", reason: v1alpha1.UnlimitedNotDelegated},
		{name: "no memory controller", cpu: "cpu pids\n", why: "no memory controller", reason: v1alpha1.UnlimitedNoMemoryController},
		{name: "a refusal", files: map[string]string{"refuse": ""}, why: "Refused.", reason: v1alpha1.UnlimitedRefused},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := newFakeManager(t)
			writeTree(t, m.dir, test.files)
			if test.cpu != "" {
				writeTree(t, m.cgroups, map[string]string{"manager/cgroup.controllers": test.cpu})
			}

			limits, err := m.limits(t)

			assert.Nil(t, limits)
			assert.ErrorContains(t, err, test.why)
			assert.Equal(t, test.reason, unlimitedReason(err))
		})
	}
	t.Run("no unit for a runner", func(t *testing.T) {
		_, err := limitsOf(t.Context(), limitsStart, "", t.TempDir(), testPC, limitSettings{}, slog.New(slog.DiscardHandler))

		assert.ErrorContains(t, err, "none of its own")
		assert.Equal(t, v1alpha1.UnlimitedNoRunnerUnit, unlimitedReason(err))
	})
}

func TestLimitsOf_AMissingCPUControllerLeavesTheMemoryLimitsOn(t *testing.T) {
	m := newFakeManager(t)
	writeTree(t, m.cgroups, map[string]string{"manager/cgroup.controllers": "memory pids\n"})

	limits, err := m.limits(t)

	require.NoError(t, err)
	assert.NotNil(t, limits)
}

// A unit that started before the limits has none, and runs to its end with
// none: a ceiling on the slice would hold it too.
func TestHoldSlice_WaitsWhileAUnitOfBeforeRuns(t *testing.T) {
	m := newFakeManager(t)
	writeTree(t, m.dir, map[string]string{"slicegroup": "/manager/bots\n"})
	writeTree(t, m.cgroups, map[string]string{
		"manager/bots/memory.current":            "1000\n",
		"manager/bots/a@1.service/cgroup.events": "populated 1\n",
		"manager/bots/a@1.service/memory.max":    "max\n",
	})

	limits, err := m.limits(t)
	require.NoError(t, err)
	assert.Empty(t, m.set(t), "while it runs")

	writeTree(t, m.cgroups, map[string]string{"manager/bots/a@1.service/cgroup.events": "populated 0\n"})
	require.NoError(t, limits.holdSlice(t.Context()))

	assert.Equal(t, []string{sliceCeiling(16 * testGiB)}, m.set(t), "once it ended")
}

// A ceiling set below what is in use would end what runs.
func TestHoldSlice_ComesDownAsTheUseFalls(t *testing.T) {
	m := newFakeManager(t)
	writeTree(t, m.dir, map[string]string{"slicegroup": "/manager/bots\n"})
	writeTree(t, m.cgroups, map[string]string{"manager/bots/memory.current": strconv.FormatUint(20*testGiB, 10) + "\n"})

	limits, err := m.limits(t)
	require.NoError(t, err)
	writeTree(t, m.cgroups, map[string]string{"manager/bots/memory.current": "1000\n"})
	require.NoError(t, limits.holdSlice(t.Context()))
	require.NoError(t, limits.holdSlice(t.Context()))

	assert.Equal(t, []string{sliceCeiling(20*testGiB + sliceMargin), sliceCeiling(16 * testGiB)}, m.set(t))
}

// A ceiling that stands is never raised, whatever the Bots use under it.
func TestHoldSlice_NeverRaisesACeilingThatStands(t *testing.T) {
	m := newFakeManager(t)
	writeTree(t, m.dir, map[string]string{"slicegroup": "/manager/bots\n"})
	uses := func(memory uint64) {
		writeTree(t, m.cgroups, map[string]string{"manager/bots/memory.current": strconv.FormatUint(memory, 10) + "\n"})
	}
	uses(16 * testGiB)
	writeTree(t, m.cgroups, map[string]string{"manager/bots/memory.max": "max\n"})

	limits, err := m.limits(t)
	require.NoError(t, err)
	first := 16*testGiB + sliceMargin
	writeTree(t, m.cgroups, map[string]string{"manager/bots/memory.max": strconv.FormatUint(first, 10) + "\n"})
	for range 2 {
		uses(first)
		require.NoError(t, limits.holdSlice(t.Context()))
	}

	assert.Equal(t, []string{sliceCeiling(first)}, m.set(t))
}

// Another slice holds more than the Bots, so nothing is set on it.
func TestLimitsOf_SetsNothingOnASliceThatIsNotTheBots(t *testing.T) {
	m := newFakeManager(t)
	writeTree(t, m.dir, map[string]string{"slice": "app.slice\n"})

	limits, err := m.limits(t)
	require.NoError(t, err)
	require.NoError(t, limits.holdUnit(t.Context(), "0123", hostworkspace.Bound{Memory: 8 * testGiB, CPUs: 4}))

	assert.Equal(t, []string{"garam-bot-runner@0123.service MemoryMax=8589934592 MemorySwapMax=0 CPUQuota=400%"}, m.set(t))
	why, reason := limits.why()
	assert.Contains(t, why, `"app.slice"`)
	assert.Equal(t, v1alpha1.UnlimitedNotInBotsSlice, reason)
}

func TestHoldUnit_SaysThatABotsUnitHasNoLimit(t *testing.T) {
	m := newFakeManager(t)
	limits, err := m.limits(t)
	require.NoError(t, err)
	writeTree(t, m.dir, map[string]string{"refuse": ""})

	require.Error(t, limits.holdUnit(t.Context(), "0123", hostworkspace.Bound{Memory: testGiB, CPUs: 1}))
	require.Error(t, limits.holdBrowser(t.Context(), "4567"))
	why, reason := limits.why()
	assert.Contains(t, why, "2 units of bots have no limit: systemctl")
	assert.Equal(t, v1alpha1.UnlimitedRefused, reason)

	require.NoError(t, os.Remove(filepath.Join(m.dir, "refuse")))
	require.NoError(t, limits.holdUnit(t.Context(), "0123", hostworkspace.Bound{Memory: testGiB, CPUs: 1}))
	require.NoError(t, limits.holdBrowser(t.Context(), "4567"))
	why, reason = limits.why()
	assert.Empty(t, why)
	assert.Empty(t, reason)
}

// The daemon's unit has a time to start in, which a manager that does not
// answer must not take.
func TestLimitsOf_AManagerThatDoesNotAnswerIsGivenUp(t *testing.T) {
	m := newFakeManager(t)
	require.NoError(t, os.WriteFile(filepath.Join(m.dir, "systemctl"), []byte("#!/bin/sh\nsleep 30\n"), 0o700)) //nolint:gosec // it is run
	began := time.Now()

	_, err := limitsOf(t.Context(), 200*time.Millisecond, testRunners, m.cgroups, testPC, limitSettings{}, slog.New(slog.DiscardHandler))

	assert.Error(t, err)
	assert.Less(t, time.Since(began), 5*time.Second)
}

func TestLimitedStart_HoldsTheUnitOnceItStarted(t *testing.T) {
	var did []string
	start := limitedStart(
		func(context.Context, string) error { did = append(did, "start"); return nil },
		func(context.Context, string) error { did = append(did, "hold"); return nil },
		true, slog.New(slog.DiscardHandler))

	require.NoError(t, start(t.Context(), "0123"))

	assert.Equal(t, []string{"start", "hold"}, did)
}

// What the wait for room reads: what the Bots' slice holds but for the
// files the kernel gives back first, and what the PC can still give out.
func TestPCLimits_ReadsWhatTheBotsUseAndThePCHasLeft(t *testing.T) {
	m := newFakeManager(t)
	limits, err := m.limits(t)
	require.NoError(t, err)
	used := limits.used(t.Context())

	n, err := used()
	require.NoError(t, err)
	assert.Zero(t, n, "nothing stands under the slice yet")

	writeTree(t, m.dir, map[string]string{"slicegroup": "/manager/bots\n"})
	writeTree(t, m.cgroups, map[string]string{
		"manager/bots/memory.current": "5000\n",
		"manager/bots/memory.stat":    "anon 1000\ninactive_file 3000\n",
		"meminfo":                     "MemTotal: 100 kB\nMemAvailable: 7 kB\n",
	})
	limits.meminfo = filepath.Join(m.cgroups, "meminfo")

	n, err = used()
	require.NoError(t, err)
	assert.EqualValues(t, 2000, n)
	n, err = limits.available()
	require.NoError(t, err)
	assert.EqualValues(t, 7<<10, n)
}

// The socket the daemon serves admits a command where no other runs.
func TestPCLimits_ServesTheWaitForRoom(t *testing.T) {
	m := newFakeManager(t)
	limits, err := m.limits(t)
	require.NoError(t, err)
	dir, err := os.MkdirTemp("", "room")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, roomSocket)
	require.NoError(t, limits.serveRoom(t.Context(), path))

	conn, err := net.Dial("unix", path)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err = io.WriteString(conn, "usual 1 -\n")
	require.NoError(t, err)
	answer, err := bufio.NewReader(conn).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "go\n", answer)
}
