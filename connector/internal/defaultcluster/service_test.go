package defaultcluster_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/report"
)

var (
	a = defaultcluster.Instance{GRN: instanceA, Org: orgA}
	b = defaultcluster.Instance{GRN: instanceB, Org: orgB}
)

// outcomes answers the instance's latest reported declaration outcomes
// by id, once it has reported.
func outcomes(w *world, instance string) map[string]report.Outcome {
	last, ok := w.garam.lastReport(instance)
	if !ok {
		return nil
	}
	out := map[string]report.Outcome{}
	for _, outcome := range last.Declarations {
		out[outcome.ID] = outcome
	}
	return out
}

func TestRun_ServesTwoInstancesEachUnderItsOwnIdentity(t *testing.T) {
	w := newWorld(t)
	w.op.set(a, b)
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceB, "bot-b", 3)
	w.garam.place(instanceB, "bot-c", 1)

	stop := w.start()
	defer stop()

	eventually(t, func() bool {
		return len(outcomes(w, instanceA)) == 1 && len(outcomes(w, instanceB)) == 2
	}, "each instance reports its own declarations")
	w.garam.mu.Lock()
	assert.NotEqual(t, w.garam.keysSeen[instanceA], w.garam.keysSeen[instanceB],
		"the two instances registered two keys")
	w.garam.mu.Unlock()
	assert.Contains(t, outcomes(w, instanceA), "bot-a")
	assert.NotContains(t, outcomes(w, instanceA), "bot-b")
	assert.EqualValues(t, 3, outcomes(w, instanceB)["bot-b"].Generation)
	eventually(t, func() bool {
		return slices.Contains(w.garam.cursors(instanceA), "c1") &&
			slices.Contains(w.garam.cursors(instanceB), "c2")
	}, "each instance polls after the cursor its own page gave")
	assert.NotContains(t, w.garam.cursors(instanceA), "c2")
}

func TestRun_ReportsEveryDeclarationNotAppliedWithTheReason(t *testing.T) {
	w := newWorld(t)
	w.op.set(a)
	w.garam.place(instanceA, "bot-a", 1)

	stop := w.start()
	defer stop()

	eventually(t, func() bool { return len(outcomes(w, instanceA)) == 1 },
		"the declaration is reported")
	got, _ := w.garam.lastReport(instanceA)
	assert.Equal(t, "reportOnly", got.Connector.Mode)
	assert.Empty(t, got.Connector.Namespaces, "no namespace is watched")
	assert.Empty(t, got.Objects)
	assert.Equal(t, "namespaceNotWatched", outcomes(w, instanceA)["bot-a"].Outcome)
	assert.Equal(t, "NotApplied: the applier is not built",
		outcomes(w, instanceA)["bot-a"].Message)
	assert.Nil(t, got.Connector.Definitions, "REP-12: no release observed, none reported")
}

func TestRun_ReportsTheReleaseOfTheDefinitionsTheApplierObserved(t *testing.T) {
	w := newWorld(t)
	w.applier.release = "0.15.0"
	w.op.set(a)
	w.garam.place(instanceA, "bot-a", 1)

	stop := w.start()
	defer stop()

	eventually(t, func() bool { return len(outcomes(w, instanceA)) == 1 },
		"the declaration is reported")
	got, _ := w.garam.lastReport(instanceA)
	assert.Equal(t, &report.Definitions{Release: "0.15.0"}, got.Connector.Definitions, "REP-12")
}

func TestRun_OneRefusedRegistrationLeavesTheOtherServed(t *testing.T) {
	w := newWorld(t)
	w.op.set(a, b)
	w.garam.refused[instanceA] = true
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceB, "bot-b", 1)

	stop := w.start()
	defer stop()

	eventually(t, func() bool { return len(outcomes(w, instanceB)) == 1 },
		"the other instance is served")
	assert.Empty(t, w.garam.cursors(instanceA), "the refused instance is not polled")
}

func TestRun_AResumedRunReadsEveryInstanceAfterItsKeptCursor(t *testing.T) {
	w := newWorld(t)
	w.op.set(a, b)
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceB, "bot-b", 1)
	w.garam.place(instanceB, "bot-c", 1)
	stop := w.start()
	eventually(t, func() bool {
		return len(outcomes(w, instanceA)) == 1 && len(outcomes(w, instanceB)) == 2
	}, "the first run reads both")
	stop()
	before := len(w.garam.cursors(instanceA))
	w.garam.place(instanceA, "bot-d", 1)
	w.applier.mu.Lock()
	w.applier.applied = nil
	w.applier.mu.Unlock()

	stop = w.start()
	defer stop()

	eventually(t, func() bool { return len(outcomes(w, instanceA)) == 2 },
		"the new declaration is read")
	assert.Equal(t, "c1", w.garam.cursors(instanceA)[before],
		"instance A resumes after its own cursor")
	assert.Equal(t, "c2", w.garam.cursors(instanceB)[len(w.garam.cursors(instanceB))-1],
		"instance B resumes after its own")
	w.applier.mu.Lock()
	defer w.applier.mu.Unlock()
	assert.Equal(t, []string{instanceA + "/bot-d"}, w.applier.applied,
		"a declaration read before is not applied again")
	w.garam.mu.Lock()
	defer w.garam.mu.Unlock()
	assert.Len(t, w.garam.keysSeen, 2, "no instance registered a second time")
}

func TestRun_DropsAnInstanceWhoseKeyGaramWithdrewAndServesTheOthers(t *testing.T) {
	w := newWorld(t)
	w.op.set(a, b)
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceB, "bot-b", 1)
	w.garam.mu.Lock()
	w.garam.revoked[instanceA] = true
	w.garam.mu.Unlock()

	stop := w.start()
	defer stop()

	eventually(t, func() bool { return len(outcomes(w, instanceB)) == 1 },
		"the other instance is served")
	w.garam.place(instanceB, "bot-c", 1)
	eventually(t, func() bool { return len(outcomes(w, instanceB)) == 2 },
		"the other instance keeps running")
	assert.Empty(t, outcomes(w, instanceA))
}

func TestRun_ReadsTheFullSetWhenACursorExpiredAndTakesBackWhatIsGone(t *testing.T) {
	w := newWorld(t)
	w.op.set(a)
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceA, "bot-b", 1)
	stop := w.start()
	defer stop()
	eventually(t, func() bool { return len(outcomes(w, instanceA)) == 2 },
		"both are read")
	w.garam.mu.Lock()
	w.garam.expired[instanceA] = true
	w.garam.changes[instanceA] = w.garam.changes[instanceA][:1]
	w.garam.mu.Unlock()
	w.garam.place(instanceA, "bot-a", 2)

	eventually(t, func() bool {
		return len(w.applier.deletions()) == 1
	}, "the declaration the full set lacks is taken back")
	eventually(t, func() bool {
		return len(outcomes(w, instanceA)) == 1 &&
			outcomes(w, instanceA)["bot-a"].Generation == 2
	}, "the report holds what the full set holds")
	assert.Equal(t, []string{instanceA + "/bot-b"}, w.applier.deletions())
}

func TestRun_ListsTheInstancesInPagesAndServesThemAll(t *testing.T) {
	w := newWorld(t)
	w.op.pageSize = 1
	w.op.set(a, b)
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceB, "bot-b", 1)

	stop := w.start()
	defer stop()

	eventually(t, func() bool {
		return len(outcomes(w, instanceA)) == 1 && len(outcomes(w, instanceB)) == 1
	}, "both pages are served")
	w.op.mu.Lock()
	defer w.op.mu.Unlock()
	assert.Equal(t, []string{"", instanceA}, w.op.asked[:2],
		"each page is asked after the one before")
}

func TestRun_StopsServingAnInstanceTheListNoLongerNames(t *testing.T) {
	w := newWorld(t)
	w.op.set(a, b)
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceB, "bot-b", 1)
	stop := w.start()
	eventually(t, func() bool {
		return len(outcomes(w, instanceA)) == 1 && len(outcomes(w, instanceB)) == 1
	}, "both are served")
	stop()
	w.op.set(b)

	stop = w.start()
	defer stop()

	w.garam.place(instanceB, "bot-c", 1)
	eventually(t, func() bool { return len(outcomes(w, instanceB)) == 2 },
		"the named instance is served")
	stop()
	polled := len(w.garam.cursors(instanceA))

	stop = w.start()
	defer stop()

	w.garam.place(instanceB, "bot-d", 1)
	eventually(t, func() bool { return len(outcomes(w, instanceB)) == 3 },
		"the named instance is served again")
	assert.Len(t, w.garam.cursors(instanceA), polled,
		"the instance the list dropped is not polled after another restart")
}

func TestRun_RotatesEachInstancesKeyAfterThirtyDaysUnderItsOwnRecord(t *testing.T) {
	w := newWorld(t)
	w.op.set(a, b)
	w.garam.place(instanceA, "bot-a", 1)
	w.garam.place(instanceB, "bot-b", 1)
	stop := w.start()
	eventually(t, func() bool {
		return len(outcomes(w, instanceA)) == 1 && len(outcomes(w, instanceB)) == 1
	}, "both are registered and served")
	stop()
	assert.Zero(t, w.garam.count(w.garam.rotated, instanceA))
	w.skew = 31 * 24 * time.Hour

	stop = w.start()
	defer stop()

	eventually(t, func() bool {
		return w.garam.count(w.garam.rotated, instanceA) == 1 &&
			w.garam.count(w.garam.rotated, instanceB) == 1
	}, "each instance's key is rotated once")
}

func TestRun_DoesNotRegisterAgainAnInstanceWhoseKeyGaramWithdrewWhileTheListNamesIt(t *testing.T) {
	w := newWorld(t)
	w.op.set(a, b)
	w.garam.place(instanceB, "bot-b", 1)
	w.garam.mu.Lock()
	w.garam.revoked[instanceA] = true
	w.garam.mu.Unlock()
	stop := w.start()
	eventually(t, func() bool {
		data, _ := os.ReadFile(filepath.Join(w.dir, "default-cluster.json"))
		return strings.Contains(string(data), `"withdrawn"`)
	}, "the withdrawal is kept")
	stop()

	stop = w.start()
	eventually(t, func() bool { return len(outcomes(w, instanceB)) == 1 },
		"the other instance is served again")
	stop()

	assert.Equal(t, 1, w.garam.count(w.garam.registered, instanceA),
		"the withdrawn instance is not registered on the next listing")
	w.op.set(b)
	stop = w.start()
	stop()
	w.op.set(a, b)
	w.garam.mu.Lock()
	w.garam.revoked[instanceA] = false
	w.garam.mu.Unlock()
	stop = w.start()
	defer stop()
	eventually(t, func() bool { return w.garam.count(w.garam.registered, instanceA) == 2 },
		"an instance the list stopped naming is registered when it is named again")
}

func TestRun_WritesNoStateForAPollThatChangedNothing(t *testing.T) {
	w := newWorld(t)
	w.op.set(a)
	w.garam.place(instanceA, "bot-a", 1)
	stop := w.start()
	defer stop()
	eventually(t, func() bool { return len(outcomes(w, instanceA)) == 1 },
		"the declaration is read")
	eventually(t, func() bool { return len(w.garam.cursors(instanceA)) >= 3 },
		"the instance is polled again")
	settled := w.saves.Load()

	before := len(w.garam.cursors(instanceA))
	eventually(t, func() bool { return len(w.garam.cursors(instanceA)) >= before+5 },
		"five more polls answer nothing new")

	assert.Equal(t, settled, w.saves.Load())
}
