package daemon_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// toolBot is a Bot that declares the controller-mode entry hub and the entry web, which names a server.
func toolBot(name string) []byte {
	return []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"` + name + `"},` +
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},` +
		`"permissions":{"tools":[{"name":"hub"},{"name":"web","server":"https://tools.example.com/mcp",` +
		`"federated":{"tokenURL":"https://id.example.com/token","audience":"tools"}}]}}}`)
}

var echo = v1alpha1.Tool{Name: "echo", Description: "Says the text back", InputSchema: json.RawMessage(`{"type":"object"}`)}

// sinkPlace is a place holding the Bot ada with hub's list given, and ada as a tool token names it.
func sinkPlace(t *testing.T) (daemon.Service, toolproxy.Bot) {
	t.Helper()
	svc := newFixture(t).start(t)
	_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", toolBot("ada"), daemon.Precondition{})
	require.NoError(t, err)
	_, err = svc.PutToolList("ada", "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{echo}})
	require.NoError(t, err)
	held, ok, err := svc.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	return svc, toolproxy.Bot{Name: "ada", UID: held.UID}
}

// startTask has ada's host report a task in hand that handles the message message.
func startTask(t *testing.T, svc daemon.Service, message string) {
	t.Helper()
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "ada", "t-1", hosting.Task{Summary: "Uses a tool", Message: message}))
}

func TestNewControllerSink_ListsTheToolsOfTheBotATokenNames(t *testing.T) {
	svc, ada := sinkPlace(t)
	sink := daemon.NewControllerSink(svc)

	got, err := sink.ControllerTools(t.Context(), ada, "hub")
	require.NoError(t, err)
	assert.Equal(t, []v1alpha1.Tool{echo}, got)

	_, _, err = svc.PutObject(v1alpha1.KindBot, "bea", toolBot("bea"), daemon.Precondition{})
	require.NoError(t, err)
	bea, _, err := svc.AccessBot("bea")
	require.NoError(t, err)
	got, err = sink.ControllerTools(t.Context(), toolproxy.Bot{Name: "bea", UID: bea.UID}, "hub")
	require.NoError(t, err)
	assert.Empty(t, got, "a declared entry the client gave no list has none")
}

func TestNewControllerSink_RefusesABotOrEntryThePlaceDoesNotHold(t *testing.T) {
	tests := []struct {
		name string
		bot  func(ada toolproxy.Bot) toolproxy.Bot
		tool string
	}{
		{name: "another uid", bot: func(ada toolproxy.Bot) toolproxy.Bot { ada.UID = "not-ada"; return ada }, tool: "hub"},
		{name: "no such Bot", bot: func(toolproxy.Bot) toolproxy.Bot { return toolproxy.Bot{Name: "zed", UID: "zed"} }, tool: "hub"},
		{name: "an entry with a server", bot: func(ada toolproxy.Bot) toolproxy.Bot { return ada }, tool: "web"},
		{name: "an undeclared entry", bot: func(ada toolproxy.Bot) toolproxy.Bot { return ada }, tool: "mail"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, ada := sinkPlace(t)
			sink := daemon.NewControllerSink(svc)

			_, err := sink.ControllerTools(t.Context(), tt.bot(ada), tt.tool)
			require.ErrorIs(t, err, toolproxy.ErrUnknown)
			_, err = sink.CallControllerTool(t.Context(), tt.bot(ada), tt.tool, "echo", json.RawMessage(`{}`))
			require.ErrorIs(t, err, toolproxy.ErrUnknown)
		})
	}
}

// A token of a deleted Bot names its uid, which a later Bot of the same name does not have.
func TestNewControllerSink_RefusesATokenOfADeletedBotToALaterBotOfItsName(t *testing.T) {
	svc, ada := sinkPlace(t)
	sink := daemon.NewControllerSink(svc)
	require.NoError(t, svc.DeleteObject(v1alpha1.KindBot, "ada", "", daemon.Precondition{}))
	_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", toolBot("ada"), daemon.Precondition{})
	require.NoError(t, err)
	_, err = svc.PutToolList("ada", "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{echo}})
	require.NoError(t, err)
	later, _, err := svc.AccessBot("ada")
	require.NoError(t, err)
	require.NotEqual(t, ada.UID, later.UID)

	_, err = sink.ControllerTools(t.Context(), ada, "hub")
	require.ErrorIs(t, err, toolproxy.ErrUnknown)
}

func TestNewControllerSink_HandsACallToTheClientAsTheBotOfTheToken(t *testing.T) {
	svc, ada := sinkPlace(t)
	sink := daemon.NewControllerSink(svc)
	startTask(t, svc, "m-1")

	type ended struct {
		answer v1alpha1.ToolAnswer
		err    error
	}
	done := make(chan ended, 1)
	go func() {
		answer, err := sink.CallControllerTool(context.Background(), ada, "hub", "echo", json.RawMessage(`{"text":"hi"}`))
		done <- ended{answer, err}
	}()
	taken := svc.TakeToolCalls(t.Context(), 5*time.Second)
	require.Len(t, taken, 1)
	assert.Equal(t, "ada", taken[0].Bot)
	assert.Equal(t, "m-1", taken[0].Task)
	assert.Equal(t, "hub", taken[0].Tool)
	assert.Equal(t, "echo", taken[0].Name)
	assert.JSONEq(t, `{"text":"hi"}`, string(taken[0].Arguments))

	answer := v1alpha1.ToolAnswer{Content: []json.RawMessage{json.RawMessage(`{"type":"text","text":"hi"}`)}}
	require.NoError(t, svc.AnswerToolCall(taken[0].ID, answer))
	got := <-done
	require.NoError(t, got.err)
	assert.Equal(t, answer, got.answer)
}

func TestNewControllerSink_AnswersAToolAbsentFromTheListAsUnknown(t *testing.T) {
	svc, ada := sinkPlace(t)
	sink := daemon.NewControllerSink(svc)
	startTask(t, svc, "m-1")

	_, err := sink.CallControllerTool(t.Context(), ada, "hub", "shout", json.RawMessage(`{}`))
	require.ErrorIs(t, err, toolproxy.ErrUnknownTool)
}

// DMN-9: the instructions are those given with the list, beside the Bot's own declaration, which the list
// leaves as it was (TOOLS-6).
func TestNewControllerSink_AnswersTheInstructionsGivenWithTheList(t *testing.T) {
	svc, ada := sinkPlace(t)
	sink, ok := daemon.NewControllerSink(svc).(toolproxy.Instructed)
	require.True(t, ok)
	before, err := svc.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)

	said, err := sink.ControllerInstructions(t.Context(), ada, "hub")
	require.NoError(t, err)
	assert.Empty(t, said)
	_, err = svc.PutToolList("ada", "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{echo}, Instructions: "You are ada."})
	require.NoError(t, err)

	said, err = sink.ControllerInstructions(t.Context(), ada, "hub")

	require.NoError(t, err)
	assert.Equal(t, "You are ada.", said)
	after, err := svc.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	assert.Equal(t, before, after)
}
