package claudeadapter_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
)

func (r *rig) asked(session, task, input string) []v1alpha1.Event {
	r.t.Helper()

	return r.runWith(session, v1alpha1.TaskRequest{ID: task, Input: []v1alpha1.Input{{Text: input}}, Suggest: true})
}

func suggested(events []v1alpha1.Event) []string {
	var texts []string
	for _, e := range events {
		if e.Type == v1alpha1.EventSuggestion {
			texts = append(texts, e.Text)
		}
	}

	return texts
}

func TestAdapter_SuggestsOnlyForATaskThatAsks(t *testing.T) {
	r := newRig(t)
	r.start("s")

	require.Empty(t, suggested(r.run("s", "plain", "hello")))
	require.Equal(t, []string{"run the tests"}, suggested(r.asked("s", "asking", "hello")))
}

func TestAdapter_SuggestsNothingThatIsNotOneLineOrOfAFailedTask(t *testing.T) {
	r := newRig(t)
	r.start("s")

	require.Empty(t, suggested(r.asked("s", "lines", askTwoLines)))
	require.Empty(t, suggested(r.asked("s", "unseen", askUnseen)))
	require.Empty(t, suggested(r.asked("s", "failed", askFail)))
}

func TestAdapter_SuggestsNothingWithAReleaseThatHasNoFlag(t *testing.T) {
	r := newRig(t, oldReleaseEnv+"=1")
	r.start("s")

	events := r.asked("s", "asking", "hello")

	require.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
	require.Empty(t, suggested(events))
}

func TestAdapter_SuggestionDoesNotHoldTheTasksEndPastItsBound(t *testing.T) {
	defer claudeadapter.SetSuggestWait(200 * time.Millisecond)()
	r := newRig(t)
	r.start("s")

	events := r.asked("s", "held", askSuggestHeld)

	require.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
	require.Equal(t, []string{"run the tests"}, suggested(events))
}

func TestAdapter_WaitsForTheTurnACommandLeftRunningBrings(t *testing.T) {
	defer claudeadapter.SetSuggestWait(200 * time.Millisecond)()
	r := newRig(t)
	r.start("s")

	events := r.asked("s", "background", askBackground)

	require.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
	var said []string
	for _, e := range events {
		if e.Type == v1alpha1.EventMessage {
			said = append(said, e.Text)
		}
	}
	require.Equal(t, []string{"started it", "the command ended"}, said)
	require.Equal(t, []string{"wait for it"}, suggested(events), "what was suggested before the command ended is not for the last answer")
}

func TestAdapter_AStopAfterTheAnswerLeavesItCompleted(t *testing.T) {
	defer claudeadapter.SetSuggestWait(time.Minute)()
	r := newRig(t)
	r.start("s")
	status, body := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "held", Input: []v1alpha1.Input{{Text: askSuggestHeld}}, Suggest: true})
	require.Equal(t, http.StatusAccepted, status, string(body))
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(r.spec.WorkingDir, "answered"))
		return err == nil
	}, time.Minute, 10*time.Millisecond)
	// The adapter has the lines the fake has written a moment after it wrote them.
	time.Sleep(500 * time.Millisecond)

	status, _ = r.do(http.MethodPost, "sessions/s/tasks/held/stop", nil)
	require.Equal(t, http.StatusAccepted, status)

	require.Equal(t, v1alpha1.OutcomeCompleted, done(t, r.ended("s", "held")).Outcome)
}

func TestAdapter_AStopOfTheConversationStartedAnewIsAStop(t *testing.T) {
	r := chatRig(t, t.TempDir())
	r.turn(oneChat, "one", "the word is plum")
	status, body := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "two", Conversation: oneChat, Input: []v1alpha1.Input{{Text: askTooLongHold}}, Suggest: true})
	require.Equal(t, http.StatusAccepted, status, string(body))
	require.Eventually(t, func() bool {
		_, body := r.do(http.MethodGet, "sessions/s/events", nil)
		return strings.Contains(string(body), "started anew")
	}, time.Minute, 10*time.Millisecond)

	status, _ = r.do(http.MethodPost, "sessions/s/tasks/two/stop", nil)
	require.Equal(t, http.StatusAccepted, status)

	require.Equal(t, v1alpha1.OutcomeStopped, done(t, r.ended("s", "two")).Outcome)
}
