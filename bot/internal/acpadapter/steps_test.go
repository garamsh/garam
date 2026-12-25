package acpadapter_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/acpadapter"
)

// ranAs runs the updates the agent of the profile named first in shapes sent, and answers each call's event, its
// result and the output it told of while it ran.
func ranAs(t *testing.T, shapes string) (calls map[string]v1alpha1.ToolCall, results map[string]v1alpha1.ToolResult, told map[string]string) {
	t.Helper()
	name, _, _ := strings.Cut(shapes, " ")
	real := acpadapter.Profiles[name]
	profile := fakeProfile()
	profile.Kinds, profile.TitledTools, profile.WholeOutput = real.Kinds, real.TitledTools, real.WholeOutput
	profile.ServerNamedTools = real.ServerNamedTools
	r := newRig(t, profile)
	spec := r.spec
	spec.Tools = []v1alpha1.Tool{{Name: "hub", URL: "http://127.0.0.1:1/mcp", TokenFile: r.path("tool-token")}}
	r.start("s", spec)

	calls, results, told = map[string]v1alpha1.ToolCall{}, map[string]v1alpha1.ToolResult{}, map[string]string{}
	for _, e := range r.run("s", "shapes", "shapes of "+shapes) {
		switch e.Type {
		case v1alpha1.EventToolCall:
			calls[e.Call.ID] = *e.Call
		case v1alpha1.EventToolUpdate:
			require.Contains(t, calls, e.Update.ID, "an update before its call")
			told[e.Update.ID] += e.Update.Output
		case v1alpha1.EventToolResult:
			results[e.Result.ID] = *e.Result
		}
	}

	return calls, results, told
}

// shown is what of a call a person is told.
func shown(c v1alpha1.ToolCall) string {
	return strings.Join([]string{string(c.Kind), c.Tool, c.Name, strconv.FormatBool(c.Server), c.Subject, c.Label}, "|")
}

func exit(t *testing.T, r v1alpha1.ToolResult) int {
	t.Helper()
	require.NotNil(t, r.ExitCode)

	return *r.ExitCode
}

// TestAdapter_ReadsTheCallsOfCodex runs the updates codex-acp 2.13.0 sent.
func TestAdapter_ReadsTheCallsOfCodex(t *testing.T) {
	calls, results, told := ranAs(t, "codex")

	assert.Equal(t, "other|hub|list_mail|true||", shown(calls["call_0"]), "a server's tool, whatever ACP calls its kind")
	assert.Contains(t, results["call_0"].Output, "CONNECTOR-CANARY")
	assert.Equal(t, "command||exec_command|false|/work/retry.yaml|", shown(calls["call_1"]))
	assert.Equal(t, "interval: 30s\n", results["call_1"].Output)
	assert.Equal(t, "command||exec_command|false|for i in 1 2 3; do echo pass $i; sleep 2; done|", shown(calls["call_3"]))
	assert.Equal(t, "pass 2\n", told["call_3"][:7], "the output while the command runs")
	assert.Equal(t, "pass 2\npass 3\n", results["call_3"].Output)
	assert.False(t, results["call_3"].IsError)
	assert.Equal(t, 0, exit(t, results["call_3"]))
	assert.Equal(t, 3, exit(t, results["call_4"]))
	assert.True(t, results["call_4"].IsError)
	assert.Equal(t, "oops\n", results["call_4"].Output)
}

// TestAdapter_ReadsTheCallsOfOpenCode runs the updates opencode 1.19.6 sent.
func TestAdapter_ReadsTheCallsOfOpenCode(t *testing.T) {
	calls, results, told := ranAs(t, "opencode")

	assert.Equal(t, "other|hub|list_mail|true||", shown(calls["call_7"]))
	assert.Equal(t, "read||read|false|/work/retry.yaml|", shown(calls["call_9"]), "the input opencode tells late")
	assert.Equal(t, "interval: 30s", results["call_9"].Output)
	assert.Equal(t, "command||bash|false|for i in 1 2 3; do echo pass $i; sleep 2; done|Run the payment tests", shown(calls["call_11"]))
	assert.Equal(t, "pass 1\n", told["call_11"][:7], "what is new of the output so far")
	assert.NotContains(t, told["call_11"], "pass 1\npass 1")
	assert.Equal(t, "pass 1\npass 2\npass 3\n", results["call_11"].Output)
	assert.False(t, results["call_11"].IsError)
	assert.Equal(t, 3, exit(t, results["call_12"]), "the command opencode calls completed")
	assert.True(t, results["call_12"].IsError)
}

// TestAdapter_ReadsTheCallsOfCodexsShell runs the updates codex-acp 2.17.0 sent, which names the shell
// it runs a command in.
func TestAdapter_ReadsTheCallsOfCodexsShell(t *testing.T) {
	calls, results, _ := ranAs(t, "codex 2.17")

	assert.Equal(t, "command||exec_command|false|/work/retry.yaml|", shown(calls["call_8"]))
	assert.Equal(t, "command||exec_command|false|for i in 1 2 3; do echo pass $i; sleep 2; done|", shown(calls["call_10"]))
	assert.Equal(t, "command||exec_command|false|echo oops; exit 3|", shown(calls["call_11"]))
	assert.Empty(t, calls["call_11"].Title, "a title that only says the command again")
	assert.Equal(t, "pass 2\npass 3\n", results["call_10"].Output)
	assert.Equal(t, 3, exit(t, results["call_11"]))
}

// TestAdapter_ReadsTheCallsOfOpenCode2 runs the updates opencode 2.6.6 sent.
func TestAdapter_ReadsTheCallsOfOpenCode2(t *testing.T) {
	calls, results, _ := ranAs(t, "opencode 2")

	assert.Equal(t, "read||read|false|/work/retry.yaml|", shown(calls["call_14"]))
	assert.True(t, results["call_15"].IsError)
	assert.Equal(t, "command||shell|false|for i in 1 2 3; do echo pass $i; sleep 2; done|Run the payment tests", shown(calls["call_16"]))
	assert.Equal(t, "pass 1\npass 2\npass 3\n", results["call_16"].Output)
	assert.Equal(t, 3, exit(t, results["call_17"]))
	assert.True(t, results["call_17"].IsError)
}

func TestAdapter_TellsTheOutputStillWaitingAsTheTaskEnds(t *testing.T) {
	profile := fakeProfile()
	profile.Kinds, profile.TitledTools = acpadapter.Profiles["opencode"].Kinds, true
	r := newRig(t, profile)
	r.start("s", r.spec)

	var told string
	for _, e := range r.run("s", "left", askLeft) {
		if e.Update != nil {
			told += e.Update.Output
		}
	}

	assert.Equal(t, "pass 1\npass 2\n", told)
}

func TestAdapter_CutsALongOutputAndTellsOfACallStillPending(t *testing.T) {
	profile := fakeProfile()
	profile.Kinds, profile.TitledTools = acpadapter.Profiles["codex"].Kinds, true
	r := newRig(t, profile)
	r.start("s", r.spec)

	var result *v1alpha1.ToolResult
	var waiting *v1alpha1.ToolCall
	for _, e := range r.run("s", "edges", askEdges) {
		if e.Result != nil {
			result = e.Result
		}
		if e.Call != nil && e.Call.ID == "waiting" {
			waiting = e.Call
		}
	}

	require.NotNil(t, result)
	require.NotNil(t, result.OutputCut)
	assert.Equal(t, 100*4096, result.OutputCut.Bytes, "what the command wrote, not what was kept of it")
	assert.LessOrEqual(t, len(result.Output), 32<<10)
	assert.NotNil(t, waiting)
}

func TestAdapter_TellsOnlyWhatIsNewOfAGrowingOutput(t *testing.T) {
	profile := fakeProfile()
	profile.Kinds, profile.TitledTools, profile.WholeOutput = acpadapter.Profiles["opencode"].Kinds, true, true
	r := newRig(t, profile)
	r.start("s", r.spec)

	var told []string
	for _, e := range r.run("s", "growing", askGrowing) {
		if e.Update != nil {
			told = append(told, e.Update.Output)
		}
	}

	assert.Equal(t, []string{"pass 1\n", "pass 2\n"}, told)
}

func TestProfiles_NameWhereOpenCodeSavesALargeResult(t *testing.T) {
	dirs := acpadapter.Profiles["opencode"].ResultDirs

	assert.Equal(t, []string{"/h/.local/share/opencode/tool-output"}, dirs([]string{"HOME=/h"}))
	assert.Equal(t, []string{"/d/opencode/tool-output"}, dirs([]string{"HOME=/h", "XDG_DATA_HOME=/d"}))
	assert.Empty(t, dirs(nil))
	assert.Nil(t, acpadapter.Profiles["codex"].ResultDirs)
	assert.Nil(t, acpadapter.Profiles["antigravity"].ResultDirs)
}
