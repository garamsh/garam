package bot

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// taskMember is a member with a task in hand, whose reports stay queued.
func taskMember() *member {
	return &member{queued: make(chan struct{}, 1), task: "t-1", message: "turn-1"}
}

// queuedSteps are the reports of steps m holds, as the steps each carries.
func queuedSteps(m *member) (reports [][]daemon.StepContent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, report := range m.tasks {
		if report.steps != nil {
			reports = append(reports, report.steps.Steps)
		}
	}
	return reports
}

// send takes the queued reports away, as a sender that sent them does.
func send(m *member, watched bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tasks = nil
	m.steps.watched = watched
}

func running(output string) daemon.StepContent {
	return daemon.StepContent{ID: "s-1", Name: "Bash", State: daemon.StepRunning, Output: output}
}

func TestMember_SendsARunningStepsOutputOnlyWhileSomebodyReadsAtMostOnceIn2Seconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := taskMember()
		m.Output(running("one\n"))
		assert.Equal(t, [][]daemon.StepContent{{}}, queuedSteps(m), "nobody is known to read: the report asks")

		send(m, false)
		m.Output(running("one\ntwo\n"))
		time.Sleep(outputEvery)
		synctest.Wait()
		assert.Equal(t, [][]daemon.StepContent{{}}, queuedSteps(m), "nobody reads")

		send(m, true)
		time.Sleep(outputEvery)
		synctest.Wait()
		assert.Equal(t, [][]daemon.StepContent{{running("one\ntwo\n")}}, queuedSteps(m))

		send(m, true)
		m.Output(running("one\ntwo\nthree\n"))
		assert.Empty(t, queuedSteps(m), "less than 2 seconds after the last")
		time.Sleep(outputEvery)
		synctest.Wait()
		assert.Len(t, queuedSteps(m), 1)
	})
}

func TestMember_JoinsTheStepsQueuedBehindTheReportBeingSent(t *testing.T) {
	m := taskMember()
	m.tasks = []taskReport{{id: m.task}}
	done := running("")
	done.State, done.Output = daemon.StepDone, "ok"
	other := daemon.StepContent{ID: "s-2", Name: "Read", State: daemon.StepRunning}
	m.Step(running(""))
	m.Step(other)
	m.Step(done)

	assert.Equal(t, [][]daemon.StepContent{{done, other}}, queuedSteps(m))
}

func TestMember_ReportsNoStepOfATaskOfNoMessage(t *testing.T) {
	m := taskMember()
	m.message = ""
	m.Step(running(""))
	m.Heard()

	assert.Empty(t, queuedSteps(m))
}

func TestMember_SaysThatTheHarnessWasHeardOfOnceInAWhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := taskMember()
		m.Heard()
		send(m, false)
		m.Heard()
		assert.Empty(t, queuedSteps(m))
		time.Sleep(newsEvery)
		m.Heard()
		assert.Equal(t, [][]daemon.StepContent{{}}, queuedSteps(m))
	})
}

func TestReports_SendsNoMoreStepsOnceAPlaceAnswersThem404(t *testing.T) {
	s := startStandIn(t)
	s.answer = func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, hosting.StepsSuffix) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	member := newTestReports(t, s.client(t, &fakeClock{at: time.Now()})).member("mira")
	member.TaskStarted("from Ada", "turn-1")
	member.Step(running(""))
	require.Eventually(t, func() bool {
		member.mu.Lock()
		defer member.mu.Unlock()
		return member.steps.off
	}, 5*time.Second, time.Millisecond)

	member.Step(running(""))
	assert.Empty(t, queuedSteps(member))
}

func TestMember_HoldsABoundedNumberOfReportsOfStepsWhileThePlaceTakesNone(t *testing.T) {
	m := taskMember()
	for i := range 3 * maxQueuedSteps {
		m.Step(daemon.StepContent{ID: fmt.Sprintf("s-%d", i), State: daemon.StepDone})
		// Another report between two keeps them from being one.
		m.Item("i-1", "work", "", nil)
		m.Usage(agent.Usage{})
	}

	held := queuedSteps(m)
	require.Len(t, held, maxQueuedSteps+1, "the one being sent aside")
	assert.Equal(t, "s-0", held[0][0].ID, "the one being sent stays")
	assert.Equal(t, fmt.Sprintf("s-%d", 3*maxQueuedSteps-1), held[len(held)-1][0].ID)
}
