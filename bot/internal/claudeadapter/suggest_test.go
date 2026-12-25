package claudeadapter_test

import (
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
