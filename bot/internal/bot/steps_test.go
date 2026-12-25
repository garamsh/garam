package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

const stepSecret = "granted-secret-value-2b9e"

// toldSteps records the steps a Driver reports.
type toldSteps struct {
	noReports
	steps, outputs []daemon.StepContent
}

func (r *toldSteps) Step(step daemon.StepContent)   { r.steps = append(r.steps, step) }
func (r *toldSteps) Output(step daemon.StepContent) { r.outputs = append(r.outputs, step) }

// stepping is a Driver on a run whose environment holds stepSecret.
func stepping() (*Driver, *toldSteps) {
	told := &toldSteps{}
	d := &Driver{cfg: DriverConfig{Tasks: told}, run: "turn-1"}
	d.know(map[string]string{"TOKEN": stepSecret})
	return d, told
}

func called(d *Driver, call agent.ToolCall) {
	d.trackStep(agent.Event{Task: d.run, Type: agent.EventToolCall, Call: &call})
}

func answered(d *Driver, result agent.ToolResult) {
	d.trackStep(agent.Event{Task: d.run, Type: agent.EventToolResult, Result: &result})
}

func piece(d *Driver, id, output string) {
	d.trackStep(agent.Event{Task: d.run, Type: agent.EventToolUpdate, Update: &agent.ToolUpdate{ID: id, Output: output}})
}

func TestSteps_ReportsACallAsItStartsAndEndsWithNoSecretInIt(t *testing.T) {
	d, told := stepping()
	called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand, Label: "Use " + stepSecret, Subject: "echo " + stepSecret})
	answered(d, agent.ToolResult{ID: "c1", Output: "said " + stepSecret + "\n"})

	require.Len(t, told.steps, 2)
	start, end := told.steps[0], told.steps[1]
	assert.Equal(t, daemon.StepRunning, start.State)
	assert.Equal(t, "Use [redacted]", start.Label)
	assert.Equal(t, "echo [redacted]", start.Command)
	assert.Empty(t, start.Subject, "a command stands in the subject's place")
	assert.Equal(t, start.ID, end.ID)
	assert.Equal(t, daemon.StepDone, end.State)
	assert.Equal(t, "said [redacted]\n", end.Output)
	for _, step := range told.steps {
		assert.NoError(t, daemon.CheckStep(step))
	}
}

func TestSteps_FailsACommandThatLeftWithAnotherCodeThan0(t *testing.T) {
	d, told := stepping()
	code := 2
	called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand})
	answered(d, agent.ToolResult{ID: "c1", ExitCode: &code})

	require.Len(t, told.steps, 2)
	assert.Equal(t, daemon.StepFailed, told.steps[1].State)
}

func TestSteps_ReportsNothingOfAResultOfNoCallNorOfTheCallThatNamesTheWork(t *testing.T) {
	d, told := stepping()
	answered(d, agent.ToolResult{ID: "unknown", Output: "a connector's answer"})
	piece(d, "unknown", "more of it\n")
	called(d, agent.ToolCall{ID: "n1", Name: "name_work", Server: true})
	answered(d, agent.ToolResult{ID: "n1", Output: "ok"})

	assert.Empty(t, told.steps)
	assert.Empty(t, told.outputs)

	called(d, agent.ToolCall{ID: "unknown", Name: "Bash"})
	answered(d, agent.ToolResult{ID: "unknown"})
	assert.Len(t, told.steps, 2, "the same result of a call that was told")
}

func TestSteps_WithholdsTheWholeOutputOfACallThatReadsAFileOfSecrets(t *testing.T) {
	d, told := stepping()
	called(d, agent.ToolCall{ID: "c1", Name: "Read", Kind: agent.ToolKindRead, Input: json.RawMessage(`{"file_path":"/work/.env"}`)})
	piece(d, "c1", "PASSWORD=hunter\n")
	answered(d, agent.ToolResult{ID: "c1", Output: "PASSWORD=hunter\n"})

	require.Len(t, told.steps, 2)
	assert.Equal(t, "[redacted]", told.steps[1].Output)
	assert.Empty(t, told.outputs)
}

func TestSteps_HoldsAPieceUntilASecretSplitAcrossTwoCanBeSeen(t *testing.T) {
	d, told := stepping()
	called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand})
	piece(d, "c1", "first\n"+stepSecret[:9])
	piece(d, "c1", stepSecret[9:]+"\n")
	answered(d, agent.ToolResult{ID: "c1"})

	require.Len(t, told.outputs, 2)
	assert.Equal(t, "first\n", told.outputs[0].Output)
	assert.Equal(t, "first\n[redacted]\n", told.outputs[1].Output)
	assert.Equal(t, "first\n[redacted]\n", told.steps[1].Output, "a result with no output keeps what came in pieces")
}

func TestSteps_LeavesOutWhatStandsPartlyInWhatTheAdapterCut(t *testing.T) {
	d, told := stepping()
	head := "before\n" + stepSecret[:12]
	tail := stepSecret[12:] + "\nafter\n"
	called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand})
	answered(d, agent.ToolResult{ID: "c1", Output: head + tail, OutputCut: &agent.Cut{Bytes: 1 << 20, At: len(head)}})

	require.Len(t, told.steps, 2)
	end := told.steps[1]
	assert.Equal(t, "before\nafter\n", end.Output)
	require.NotNil(t, end.OutputCut)
	assert.Equal(t, len("before\n"), end.OutputCut.At)
	assert.Equal(t, 1<<20, end.OutputCut.Bytes)
	assert.NoError(t, daemon.CheckStep(end))
}

func TestSteps_CutsAnOutputToAStepsSizeAfterItsSecretsAreOut(t *testing.T) {
	d, told := stepping()
	output := strings.Repeat("x", keptEnd-10) + stepSecret + strings.Repeat("é\n", daemon.MaxStepOutput)
	called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand, Subject: strings.Repeat("é", 4<<10)})
	answered(d, agent.ToolResult{ID: "c1", Output: output})

	require.Len(t, told.steps, 2)
	end := told.steps[1]
	assert.LessOrEqual(t, len(end.Output), daemon.MaxStepOutput)
	assert.NotContains(t, end.Output, stepSecret[:10])
	require.NotNil(t, end.OutputCut)
	assert.Greater(t, end.OutputCut.Bytes, len(end.Output))
	assert.NoError(t, daemon.CheckStep(end))
}

func TestSteps_LeavesOutTheWordsBesideWhatACutSubjectLost(t *testing.T) {
	d, told := stepping()
	subject := "send " + stepSecret[:8] + "…" + stepSecret[17:] + " now"
	called(d, agent.ToolCall{ID: "c1", Name: "Fetch", Kind: agent.ToolKindFetch, Subject: subject, SubjectBytes: 4000})

	require.Len(t, told.steps, 1)
	assert.Equal(t, "send … now", told.steps[0].Subject)
}

func TestSteps_CancelsWhatStillRunsAsTheTaskEnds(t *testing.T) {
	d, told := stepping()
	called(d, agent.ToolCall{ID: "c1", Name: "Agent", Agent: "Explore"})
	d.trackStep(agent.Event{Task: d.run, Type: agent.EventToolCall, Parent: "c1", Call: &agent.ToolCall{ID: "c2", Name: "Grep"}})
	d.endSteps()

	require.Len(t, told.steps, 4)
	assert.Equal(t, agent.ToolKindSubagent, told.steps[0].Kind)
	assert.Equal(t, told.steps[0].ID, told.steps[1].Parent)
	assert.Equal(t, daemon.StepCancelled, told.steps[2].State)
	assert.Equal(t, daemon.StepCancelled, told.steps[3].State)
}

// A run whose environment is not read may print a secret nothing knows.
func TestSteps_ReportsNoStepWhileTheTasksSecretsAreNotKnown(t *testing.T) {
	told := &toldSteps{}
	d := &Driver{cfg: DriverConfig{Tasks: told}, run: "turn-1"}
	called(d, agent.ToolCall{ID: "c1", Name: "Bash"})
	answered(d, agent.ToolResult{ID: "c1", Output: "anything"})
	d.endSteps()
	assert.Empty(t, told.steps)

	d.know(nil)
	called(d, agent.ToolCall{ID: "c2", Name: "Bash"})
	assert.Len(t, told.steps, 1, "the same call once they are known")
}

func TestSteps_PutsNoSecretOfAnyFieldInWhatReachesThePlace(t *testing.T) {
	stand := startStandIn(t)
	stand.answer = func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, hosting.StepsSuffix) {
			_, _ = w.Write([]byte(`{"watched":false}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	member := newTestReports(t, stand.client(t, &fakeClock{at: time.Now()})).member("mira")
	member.TaskStarted("from Ada", "turn-1")
	d := &Driver{cfg: DriverConfig{Tasks: member}, run: "turn-1"}
	d.know(map[string]string{"TOKEN": stepSecret})

	said := "a " + stepSecret + " b"
	for id, kind := range map[string]agent.ToolKind{"-command": agent.ToolKindCommand, "-unknown": agent.ToolKind(stepSecret)} {
		d.trackStep(agent.Event{Task: d.run, Type: agent.EventToolCall, Parent: stepSecret, Call: &agent.ToolCall{
			ID: stepSecret + id, Name: said, Tool: said, Label: said, Title: said, Subject: said,
			Kind: kind, Agent: said, Server: true,
		}})
		piece(d, stepSecret+id, said+"\n")
		answered(d, agent.ToolResult{ID: stepSecret + id, Output: said})
	}

	require.Eventually(t, func() bool {
		var ended int
		for _, r := range stand.requests() {
			ended += strings.Count(r.body, `"state":"done"`)
		}
		return ended == 2
	}, 5*time.Second, time.Millisecond)
	for _, r := range stand.requests() {
		assert.NotContains(t, r.path+r.query+r.body+fmt.Sprint(r.header), stepSecret)
	}
}

func TestSteps_LeavesOutOfALineWhatDoesNotShowAndTheSecretItHid(t *testing.T) {
	d, told := stepping()
	hidden := stepSecret[:8] + "\u200b" + stepSecret[8:]
	called(d, agent.ToolCall{
		ID: "c1", Name: "Fe\u200btch", Tool: "docs \u26a0\ufe0f", Kind: agent.ToolKindFetch,
		Label: "a\u202eb\nc \u26a0\ufe0f \U0001f468\u200d\U0001f469", Title: "look \u2764\ufe0f", Subject: "get " + hidden,
	})

	require.Len(t, told.steps, 1)
	step := told.steps[0]
	assert.Equal(t, "Fetch", step.Name)
	assert.Equal(t, "docs \u26a0", step.Tool)
	assert.Equal(t, "ab c \u26a0 \U0001f468\U0001f469", step.Label)
	assert.Equal(t, "look \u2764", step.Title)
	assert.Equal(t, "get [redacted]", step.Subject)
	assert.NoError(t, daemon.CheckStep(step))
}

func TestSteps_LeavesOutTheWordsAtEveryGapOfACutCommand(t *testing.T) {
	for name, subject := range map[string]string{
		"a … of the command's own before the gap": "echo … then send " + stepSecret[:12] + "…" + " now",
		"a key that began in what was left out":   "cat <<EOF\n…\nMIIEpQIBAAKCAQEA0abcdefgh\nqrstuvwxyz012345\n-----END PRIVATE KEY-----\nEOF",
	} {
		d, told := stepping()
		called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand, Subject: subject, SubjectBytes: 4000})

		require.Len(t, told.steps, 1, name)
		for _, gone := range []string{stepSecret[:12], "MIIEpQ", "qrstuv"} {
			assert.NotContains(t, told.steps[0].Command, gone, name)
		}
	}
}

func TestSteps_TakesACutCommandFromItsArgumentsWhereThoseCameWhole(t *testing.T) {
	d, told := stepping()
	whole := "echo " + stepSecret + " && " + strings.Repeat("true && ", 400) + "true"
	input, err := json.Marshal(map[string]string{"command": whole})
	require.NoError(t, err)
	called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand, Subject: "echo…true", SubjectBytes: len(whole), Input: input})
	answered(d, agent.ToolResult{ID: "c1", Output: "fine\n"})

	require.Len(t, told.steps, 2)
	assert.True(t, strings.HasPrefix(told.steps[0].Command, "echo [redacted] && true"), "the command as it was")
	assert.Equal(t, "fine\n", told.steps[1].Output, "nothing of it was left out, so its output shows")
}

func TestSteps_WithholdsTheOutputOfACommandOrASearchItCannotSeeWhole(t *testing.T) {
	for name, call := range map[string]agent.ToolCall{
		"a command that came cut":           {Name: "Bash", Kind: agent.ToolKindCommand, Subject: "grep a…b", SubjectBytes: 4000},
		"a search whose arguments were out": {Name: "Grep", Kind: agent.ToolKindSearch, InputBytes: 100000},
		"a search whose arguments came cut": {Name: "Grep", Kind: agent.ToolKindSearch, Input: json.RawMessage(`{}`), InputBytes: 100000},
	} {
		d, told := stepping()
		call.ID = "c1"
		called(d, call)
		answered(d, agent.ToolResult{ID: "c1", Output: "line of a file\n"})

		require.Len(t, told.steps, 2, name)
		assert.Equal(t, "[redacted]", told.steps[1].Output, name)
	}

	d, told := stepping()
	called(d, agent.ToolCall{ID: "c2", Name: "Grep", Kind: agent.ToolKindSearch})
	d.trackStep(agent.Event{Task: d.run, Type: agent.EventToolUpdate, Update: &agent.ToolUpdate{ID: "c2", InputBytes: 100000}})
	answered(d, agent.ToolResult{ID: "c2", Output: "line of a file\n"})

	require.Len(t, told.steps, 2)
	assert.Equal(t, "[redacted]", told.steps[1].Output, "arguments left out of an update")
}

func TestSteps_AnIdentifierUsedAgainKeepsWhatEitherCallWithholds(t *testing.T) {
	plain := agent.ToolCall{ID: "c1", Name: "Read", Kind: agent.ToolKindRead, Subject: "README.md"}
	secret := agent.ToolCall{ID: "c1", Name: "Read", Kind: agent.ToolKindRead, Subject: "/work/.env"}
	for name, calls := range map[string][]agent.ToolCall{"the later reads it": {plain, secret}, "the earlier read it": {secret, plain}} {
		d, told := stepping()
		for _, call := range calls {
			called(d, call)
		}
		answered(d, agent.ToolResult{ID: "c1", Output: "PLAIN=1\n"})

		assert.Equal(t, "[redacted]", told.steps[len(told.steps)-1].Output, name)
	}
}

func TestSteps_TakesSecretsOutBeforeALineAndACommandAreCut(t *testing.T) {
	d, told := stepping()
	before := func(most int) string { return strings.Repeat("a", most-12) + " " + stepSecret }
	called(d, agent.ToolCall{ID: "c1", Name: "Fetch", Kind: agent.ToolKindFetch, Label: before(daemon.MaxStepTitle)})
	called(d, agent.ToolCall{ID: "c2", Name: "Bash", Kind: agent.ToolKindCommand, Subject: before(daemon.MaxStepCommand)})

	require.Len(t, told.steps, 2)
	assert.NotContains(t, told.steps[0].Label, stepSecret[:8])
	assert.NotContains(t, told.steps[1].Command, stepSecret[:8])
}

func TestSteps_TakesOutTheHostsCredentials(t *testing.T) {
	told := &toldSteps{}
	d := &Driver{cfg: DriverConfig{Tasks: told, Credentials: func() []string { return []string{stepSecret} }}, run: "turn-1"}
	d.know(nil)

	called(d, agent.ToolCall{ID: "c1", Name: "Fetch", Label: "use " + stepSecret})

	require.Len(t, told.steps, 1)
	assert.Equal(t, "use [redacted]", told.steps[0].Label)
}

func TestSteps_TakesOutACredentialTheHostGotWhileTheTaskRuns(t *testing.T) {
	call := agent.Event{Seq: 1, Task: "turn-1", Type: agent.EventToolCall, Call: &agent.ToolCall{ID: "c1", Name: "Fetch", Label: "use " + stepSecret}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"events": []agent.Event{call}, "next": 1})
	}))
	t.Cleanup(server.Close)
	dial := func(ctx context.Context) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
	held := "the-first-credential"
	told := &toldSteps{}
	d := &Driver{
		cfg:    DriverConfig{Tasks: told, Logger: slog.New(slog.DiscardHandler), Credentials: func() []string { return []string{held} }},
		client: newAdapterClient(&redialer{dial: dial, sleep: sleep}, func() (string, string) { return "token", "" }),
		run:    "turn-1", called: true, acted: map[string]bool{},
	}
	d.know(nil)
	held = stepSecret

	require.NoError(t, d.read(t.Context(), 0))

	require.Len(t, told.steps, 1)
	assert.Equal(t, "use [redacted]", told.steps[0].Label)
}

func TestSteps_PutsNoSecretOfARunningStepInWhatReachesThePlace(t *testing.T) {
	stand := startStandIn(t)
	stand.answer = func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, hosting.StepsSuffix) {
			_, _ = w.Write([]byte(`{"watched":true}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	member := newTestReports(t, stand.client(t, &fakeClock{at: time.Now()})).member("mira")
	member.TaskStarted("from Ada", "turn-1")
	d := &Driver{cfg: DriverConfig{Tasks: member}, run: "turn-1"}
	d.know(map[string]string{"TOKEN": stepSecret})
	sent := func(words ...string) func() bool {
		return func() bool {
			return slices.ContainsFunc(stand.requests(), func(r received) bool {
				return !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(r.body, word) })
			})
		}
	}

	called(d, agent.ToolCall{ID: "c1", Name: "Bash", Kind: agent.ToolKindCommand, Label: "use " + stepSecret, Subject: "echo " + stepSecret})
	require.Eventually(t, sent(`"state":"running"`, `"label":"use [redacted]"`, `"command":"echo [redacted]"`), 5*time.Second, time.Millisecond)
	piece(d, "c1", "said "+stepSecret+"\n")
	require.Eventually(t, sent(`"state":"running"`, `"output":"said [redacted]\n"`), 10*time.Second, 10*time.Millisecond)

	for _, r := range stand.requests() {
		assert.NotContains(t, r.path+r.query+r.body+fmt.Sprint(r.header), stepSecret)
	}
}
