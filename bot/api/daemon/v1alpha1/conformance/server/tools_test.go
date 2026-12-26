//go:build conformance

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// since060 skips a test of release 0.6.0 against a daemon that serves an earlier one.
func since060(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 6) {
				t.Skipf("the daemon serves %s %s, before 0.6.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

// The entries of toolBot: hub is a controller-mode one, web one with a server.
const (
	hubTool = "hub"
	webTool = "web"
)

// toolBot puts a Bot that declares hubTool in controller mode and webTool with a server.
func toolBot(t *testing.T, name string) {
	t.Helper()
	tools := `,"permissions":{"tools":[{"name":"hub"},{"name":"web","server":"https://tools.example.com/mcp",` +
		`"federated":{"tokenURL":"https://id.example.com/token","audience":"tools"}}]}`
	body := fmt.Sprintf(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":%q},`+
		`"spec":{"persona":{"role":"Tool user"},"agent":{"harness":"claude-code"}%s}}`, name, tools)
	put := api(t, http.MethodPut, "/objects/Bot/"+name, []byte(body))
	require.Equal(t, http.StatusCreated, put.status, put.raw)
}

func toolPath(bot, tool string) string { return "/objects/Bot/" + bot + "/tools/" + tool }

// echoList offers one tool, echo, of one string argument.
const echoList = `{"instructions":"You are the echo.","tools":[{"name":"echo","description":"Says the text back",` +
	`"inputSchema":{"type":"object","properties":{"text":{"type":"string"}}}}]}`

func putList(t *testing.T, bot string) {
	t.Helper()
	got := api(t, http.MethodPut, toolPath(bot, hubTool), []byte(echoList))
	require.Equal(t, http.StatusOK, got.status, got.raw)
}

// toolResult is what the fixture's tool call prints.
type toolResult struct {
	Result   *v1alpha1.ToolAnswer `json:"result"`
	RPCError *struct {
		Code int `json:"code"`
	} `json:"rpcError"`
	err error // the fixture failed, or was ended
}

// callTool calls bot's hub tool name with arguments as its harness does, and answers how the call
// ended on the channel it returns.
func callTool(t *testing.T, bot, name, arguments string) <-chan toolResult {
	t.Helper()
	_, ended := startCall(t, bot, name, arguments, nil)
	return ended
}

// startCall is callTool with the fixture's process, so a test can end the harness's request, and
// with the arguments read from stdin where it is not nil, as a call too large for a command line is.
func startCall(t *testing.T, bot, name, arguments string, stdin []byte) (*exec.Cmd, <-chan toolResult) {
	t.Helper()
	if stdin != nil {
		arguments = "-"
	}
	command := exec.Command(fixture[0], append(append([]string(nil), fixture[1:]...), //nolint:gosec
		"tool", "call", bot, hubTool, name, arguments)...)
	if stdin != nil {
		command.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	require.NoError(t, command.Start())
	ended := make(chan toolResult, 1)
	go func() {
		var got toolResult
		err := command.Wait()
		if err == nil {
			err = json.Unmarshal(stdout.Bytes(), &got)
		}
		if err != nil {
			got.err = fmt.Errorf("fixture tool call: %w: %s%s", err, stdout.String(), stderr.String())
		}
		ended <- got
	}()
	return command, ended
}

func ended(t *testing.T, calls <-chan toolResult, within time.Duration) toolResult {
	t.Helper()
	select {
	case got := <-calls:
		require.NoError(t, got.err)
		return got
	case <-time.After(within):
		require.FailNow(t, "the call did not end", "within %s", within)
		return toolResult{}
	}
}

// toolErrorCode is the code a tool error's text starts with (CALL-8), or "" for no tool error.
func toolErrorCode(t *testing.T, got toolResult) string {
	t.Helper()
	require.NotNil(t, got.Result, "the call ended with a result")
	if !got.Result.IsError {
		return ""
	}
	require.Len(t, got.Result.Content, 1, "a tool error is one text block (CALL-8)")
	var block struct{ Type, Text string }
	require.NoError(t, json.Unmarshal(got.Result.Content[0], &block))
	assert.Equal(t, "text", block.Type)
	code, _, found := strings.Cut(block.Text, ":")
	assert.True(t, found, "a tool error's text starts with its code and a colon: %q", block.Text)
	return code
}

// pendingCall waits for bot's one call no poll has taken, and answers its identifier.
func pendingCall(t *testing.T, bot string) string {
	t.Helper()
	var pending struct {
		IDs []string `json:"ids"`
	}
	for start := time.Now(); len(pending.IDs) == 0 && time.Since(start) < v1alpha1.ToolClaimWindow/2; {
		require.NoError(t, json.Unmarshal(run(t, "tool", "pending", bot), &pending))
	}
	require.Len(t, pending.IDs, 1, "calls of %s no poll took", bot)
	return pending.IDs[0]
}

// pollFor polls until it has taken n calls of bot, failing after within.
func pollFor(t *testing.T, bot string, n int, within time.Duration) []v1alpha1.ToolCall {
	t.Helper()
	var taken []v1alpha1.ToolCall
	for start := time.Now(); len(taken) < n && time.Since(start) < within; {
		got := api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=1", nil)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		var calls v1alpha1.ToolCalls
		got.unmarshal(t, &calls)
		for _, c := range calls.Calls {
			if c.Bot == bot {
				taken = append(taken, c)
			}
		}
	}
	require.Len(t, taken, n, "calls of %s taken", bot)
	return taken
}

func toolsKeepList(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	read := func() answer { return api(t, http.MethodGet, toolPath(bot, hubTool), nil) }
	got := read()
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var list v1alpha1.ToolList
	got.unmarshal(t, &list)
	require.Len(t, list.Tools, 1)
	assert.Equal(t, "echo", list.Tools[0].Name)
	assert.Equal(t, "You are the echo.", list.Instructions, "TOOLS-6")
	assert.JSONEq(t, `{"type":"object","properties":{"text":{"type":"string"}}}`, string(list.Tools[0].InputSchema))

	run(t, "restart")
	assert.Equal(t, http.StatusOK, read().status, "a list is kept across a restart (TOOLS-4)")

	assert.Equal(t, http.StatusNoContent, api(t, http.MethodDelete, toolPath(bot, hubTool), nil).status)
	gone := read()
	assert.Equal(t, http.StatusNotFound, gone.status, gone.raw)
	assert.Equal(t, http.StatusNotFound, api(t, http.MethodDelete, toolPath(bot, hubTool), nil).status)

	putList(t, bot)
	require.Equal(t, http.StatusNoContent, api(t, http.MethodDelete, "/objects/Bot/"+bot, nil).status)
	toolBot(t, bot)
	assert.Equal(t, http.StatusNotFound, read().status, "a list is dropped with its Bot (TOOLS-4)")
}

func toolsRefuseList(t *testing.T) {
	bot := unique("tools")
	missing := api(t, http.MethodPut, toolPath(unique("absent"), hubTool), []byte(echoList))
	assert.Equal(t, http.StatusNotFound, missing.status, missing.raw)
	toolBot(t, bot)
	for _, tool := range []string{webTool, "absent"} {
		got := api(t, http.MethodPut, toolPath(bot, tool), []byte(echoList))
		assert.Equal(t, http.StatusConflict, got.status, "%s: %s", tool, got.raw)
		assert.Equal(t, v1alpha1.ErrToolNotDeclared, got.code, tool)
	}
	putList(t, bot)
	for _, broken := range []string{
		`{"tools":[{"name":"two words","inputSchema":{"type":"object"}}]}`,
		`{"tools":[{"name":"echo","inputSchema":{"type":"object"}},{"name":"echo","inputSchema":{"type":"object"}}]}`,
		`{"tools":[{"name":"echo","inputSchema":{"type":"string"}}]}`,
		`{"tools":[{"name":"echo"}]}`,
		`{"tools":"echo"}`,
	} {
		got := api(t, http.MethodPut, toolPath(bot, hubTool), []byte(broken))
		assert.Equal(t, http.StatusBadRequest, got.status, "%s: %s", broken, got.raw)
		assert.Equal(t, v1alpha1.ErrInvalidRequest, got.code, broken)
	}
	var list v1alpha1.ToolList
	api(t, http.MethodGet, toolPath(bot, hubTool), nil).unmarshal(t, &list)
	require.Len(t, list.Tools, 1, "a refused list leaves the one held (TOOLS-2)")
	assert.Equal(t, "echo", list.Tools[0].Name)
}

func toolsAreTheOwnersAlone(t *testing.T) {
	var controller struct {
		Socket string `json:"socket"`
		Owner  int    `json:"owner"`
	}
	require.NoError(t, json.Unmarshal(run(t, "controller-socket"), &controller))
	assert.NotEqual(t, os.Getuid(), controller.Owner)
	bot := unique("tools")
	toolBot(t, bot)
	for _, route := range []struct{ method, path, body string }{
		{http.MethodPut, toolPath(bot, hubTool), echoList},
		{http.MethodGet, toolPath(bot, hubTool), ""},
		{http.MethodDelete, toolPath(bot, hubTool), ""},
		{http.MethodGet, v1alpha1.ToolCallsPath + "?wait=0", ""},
		{http.MethodPut, v1alpha1.ToolCallsPath + "/any", `{"content":[]}`},
		{http.MethodPost, v1alpha1.ToolHandoverPath, ""},
	} {
		got := do(t, controller.Socket, route.method, v1alpha1.Prefix+route.path, []byte(route.body))
		assert.Equal(t, http.StatusForbidden, got.status, "TOOLS-5: %s %s: %s", route.method, route.path, got.raw)
		assert.Equal(t, v1alpha1.ErrToolForbidden, got.code, "TOOLS-5: %s %s", route.method, route.path)
	}
	// Control: the place owner's account is served the same routes.
	putList(t, bot)
	owner := api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=0", nil)
	assert.Equal(t, http.StatusOK, owner.status, owner.raw)
}

func toolsDeliverOnce(t *testing.T) {
	bot, message := unique("tools"), unique("task")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", message)
	calls := callTool(t, bot, "echo", `{"text":"hi"}`)
	pending := pendingCall(t, bot)
	early := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+pending, []byte(`{"content":[]}`))
	assert.Equal(t, http.StatusNotFound, early.status, "a call no poll took was given to no client (CALL-5): %s", early.raw)
	taken := pollFor(t, bot, 1, 10*time.Second)[0]
	assert.Equal(t, pending, taken.ID, "the call stays open after an answer it was not given")
	assert.Equal(t, bot, taken.Bot, "CALL-2")
	assert.Equal(t, message, taken.Task, "CALL-2")
	assert.Equal(t, hubTool, taken.Tool)
	assert.Equal(t, "echo", taken.Name)
	assert.JSONEq(t, `{"text":"hi"}`, string(taken.Arguments))
	assert.WithinDuration(t, time.Now().Add(v1alpha1.ToolCallTimeout), taken.Deadline, 10*time.Second, "CALL-7")

	again := api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=0", nil)
	var none v1alpha1.ToolCalls
	again.unmarshal(t, &none)
	for _, c := range none.Calls {
		assert.NotEqual(t, taken.ID, c.ID, "a call is answered to one poll at most (CALL-4)")
	}

	broken := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID, []byte(`{"content":[{"text":"no type"}]}`))
	assert.Equal(t, http.StatusBadRequest, broken.status, "CALL-5: %s", broken.raw)
	answered := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID,
		[]byte(`{"content":[{"type":"text","text":"hi"}],"structuredContent":{"said":"hi"}}`))
	require.Equal(t, http.StatusNoContent, answered.status, answered.raw)
	got := ended(t, calls, 10*time.Second)
	assert.Empty(t, toolErrorCode(t, got))
	require.Len(t, got.Result.Content, 1)
	assert.JSONEq(t, `{"type":"text","text":"hi"}`, string(got.Result.Content[0]))
	assert.JSONEq(t, `{"said":"hi"}`, string(got.Result.StructuredContent))

	twice := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID, []byte(`{"content":[]}`))
	assert.Equal(t, http.StatusNotFound, twice.status, "an answered call is not open (CALL-5): %s", twice.raw)
	assert.Equal(t, http.StatusBadRequest, api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=51", nil).status, "CALL-3")
}

// toolsHandedOver has a client say that another serves next.
func toolsHandedOver(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	waiting := make(chan answer, 1)
	go func() { waiting <- api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=30", nil) }()
	time.Sleep(500 * time.Millisecond)
	said := api(t, http.MethodPost, v1alpha1.ToolHandoverPath, nil)
	require.Equal(t, http.StatusNoContent, said.status, said.raw)
	select {
	case poll := <-waiting:
		require.Equal(t, http.StatusOK, poll.status, poll.raw)
	case <-time.After(10 * time.Second):
		t.Fatal("a poll goes on after the handover (CALL-11)")
	}
	calls := callTool(t, bot, "echo", `{"text":"hi"}`)
	select {
	case got := <-calls:
		t.Fatalf("the call ended before the next client served: %+v", got)
	case <-time.After(v1alpha1.ToolClaimWindow + 2*time.Second):
	}
	taken := pollFor(t, bot, 1, 10*time.Second)[0]
	answered := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID, []byte(`{"content":[{"type":"text","text":"hi"}]}`))
	require.Equal(t, http.StatusNoContent, answered.status, answered.raw)
	assert.Empty(t, toolErrorCode(t, ended(t, calls, 10*time.Second)))
	unserved := ended(t, callTool(t, bot, "echo", `{"text":"hi"}`), v1alpha1.ToolClaimWindow+10*time.Second)
	assert.Equal(t, v1alpha1.ToolErrNoClient, toolErrorCode(t, unserved), "a poll ended the handover (CALL-11)")
}

// toolsHandedOverLate has a client say so once a call has arrived that it does not take.
func toolsHandedOverLate(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	// A poll ends the wait of CALL-11 that a handover before this test began.
	require.Equal(t, http.StatusOK, api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=0", nil).status)
	calls := callTool(t, bot, "echo", `{"text":"hi"}`)
	time.Sleep(v1alpha1.ToolClaimWindow / 2)
	require.Equal(t, http.StatusNoContent, api(t, http.MethodPost, v1alpha1.ToolHandoverPath, nil).status)
	select {
	case got := <-calls:
		t.Fatalf("the call ended before the next client served (CALL-11): %+v", got)
	case <-time.After(v1alpha1.ToolClaimWindow):
	}
	taken := pollFor(t, bot, 1, 10*time.Second)[0]
	answered := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID, []byte(`{"content":[{"type":"text","text":"hi"}]}`))
	require.Equal(t, http.StatusNoContent, answered.status, answered.raw)
	assert.Empty(t, toolErrorCode(t, ended(t, calls, 10*time.Second)))
}

func toolsNoClient(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	// A poll ends the wait of CALL-11 that a restart before this test began.
	require.Equal(t, http.StatusOK, api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=0", nil).status)
	start := time.Now()
	got := ended(t, callTool(t, bot, "echo", `{"text":"hi"}`), v1alpha1.ToolClaimWindow+10*time.Second)
	assert.Equal(t, v1alpha1.ToolErrNoClient, toolErrorCode(t, got), "CALL-7")
	assert.GreaterOrEqual(t, time.Since(start), v1alpha1.ToolClaimWindow-time.Second, "the call waits for a client")
}

func toolsDeadline(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	calls := callTool(t, bot, "echo", `{"text":"hi"}`)
	taken := pollFor(t, bot, 1, 10*time.Second)[0]
	run(t, "tool", "lapse")
	assert.Equal(t, v1alpha1.ToolErrTimedOut, toolErrorCode(t, ended(t, calls, 10*time.Second)), "CALL-7")
	late := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID, []byte(`{"content":[]}`))
	assert.Equal(t, http.StatusNotFound, late.status, "an ended call is not open (CALL-5): %s", late.raw)
}

func toolsNoTaskOrTool(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	got := ended(t, callTool(t, bot, "echo", `{"text":"hi"}`), 10*time.Second)
	assert.Equal(t, v1alpha1.ToolErrNoTask, toolErrorCode(t, got), "CALL-2")
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	unknown := ended(t, callTool(t, bot, "absent", `{}`), 10*time.Second)
	require.NotNil(t, unknown.RPCError, "CALL-10")
	assert.Equal(t, -32602, unknown.RPCError.Code, "CALL-10")

	run(t, "task", "end", bot, v1alpha1.OutcomeDone)
	stale := ended(t, callTool(t, bot, "echo", `{"text":"hi"}`), 10*time.Second)
	assert.Equal(t, v1alpha1.ToolErrNoTask, toolErrorCode(t, stale), "a task that ended is not in hand (CALL-2)")
	next := unique("task")
	run(t, "task", "start", bot, "Uses a tool again", "--message", next)
	calls := callTool(t, bot, "echo", `{"text":"hi"}`)
	taken := pollFor(t, bot, 1, 10*time.Second)[0]
	assert.Equal(t, next, taken.Task, "a call names the task in hand, not one that ended (CALL-2)")
	answered := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID, []byte(`{"content":[]}`))
	require.Equal(t, http.StatusNoContent, answered.status, answered.raw)
	assert.Empty(t, toolErrorCode(t, ended(t, calls, 10*time.Second)))
}

func toolsTooLarge(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	large := []byte(`{"text":"` + strings.Repeat("x", v1alpha1.MaxToolPayload) + `"}`)
	_, calls := startCall(t, bot, "echo", "", large)
	assert.Equal(t, v1alpha1.ToolErrTooLarge, toolErrorCode(t, ended(t, calls, 10*time.Second)), "CALL-6")
	got := api(t, http.MethodGet, v1alpha1.ToolCallsPath+"?wait=0", nil)
	var none v1alpha1.ToolCalls
	got.unmarshal(t, &none)
	for _, c := range none.Calls {
		assert.NotEqual(t, bot, c.Bot, "a call past 1 MiB is not held (CALL-6)")
	}
}

func toolsBotDeleted(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	calls := callTool(t, bot, "echo", `{"text":"hi"}`)
	taken := pollFor(t, bot, 1, 10*time.Second)[0]
	deleted := api(t, http.MethodDelete, "/objects/Bot/"+bot, nil)
	require.Less(t, deleted.status, http.StatusMultipleChoices, deleted.raw)
	assert.Equal(t, v1alpha1.ToolErrBotDeleted, toolErrorCode(t, ended(t, calls, 10*time.Second)), "CALL-7")
	late := api(t, http.MethodPut, v1alpha1.ToolCallsPath+"/"+taken.ID, []byte(`{"content":[]}`))
	assert.Equal(t, http.StatusNotFound, late.status, "an ended call is not open (CALL-5): %s", late.raw)
}

func toolsHarnessGone(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses a tool", "--message", unique("task"))
	command, calls := startCall(t, bot, "echo", `{"text":"hi"}`, nil)
	pendingCall(t, bot)
	require.NoError(t, command.Process.Kill())
	<-calls
	var pending struct {
		IDs []string `json:"ids"`
	}
	assert.Eventually(t, func() bool {
		require.NoError(t, json.Unmarshal(run(t, "tool", "pending", bot), &pending))
		return len(pending.IDs) == 0
	}, v1alpha1.ToolClaimWindow/2, 100*time.Millisecond, "a call ends with the harness's request (CALL-7)")
}

func toolsHold16(t *testing.T) {
	bot := unique("tools")
	toolBot(t, bot)
	putList(t, bot)
	run(t, "task", "start", bot, "Uses tools", "--message", unique("task"))
	var open []<-chan toolResult
	for range v1alpha1.MaxOpenToolCalls {
		open = append(open, callTool(t, bot, "echo", `{"text":"hi"}`))
	}
	pollFor(t, bot, v1alpha1.MaxOpenToolCalls, 20*time.Second)
	past := ended(t, callTool(t, bot, "echo", `{"text":"hi"}`), 10*time.Second)
	assert.Equal(t, v1alpha1.ToolErrTooManyCalls, toolErrorCode(t, past), "CALL-9")
	run(t, "tool", "lapse")
	for _, calls := range open {
		assert.Equal(t, v1alpha1.ToolErrTimedOut, toolErrorCode(t, ended(t, calls, 10*time.Second)))
	}
}
