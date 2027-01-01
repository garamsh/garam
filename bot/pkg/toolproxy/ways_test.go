package toolproxy_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	toolproxyapi "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// wayToken is a token of hub of the rig's bot's way.
func (g *controllerRig) wayToken(t *testing.T, way string) string {
	t.Helper()
	token, life, err := g.mode.IssueOf(t.Context(), g.sink.bot, "hub", way, "")
	require.NoError(t, err)
	require.Equal(t, toolproxyapi.MaxTokenLife, life)
	return token
}

// statusOf is the status hub answers token.
func (g *controllerRig) statusOf(t *testing.T, token string) int {
	t.Helper()
	status, code := g.post(t, "hub", token)
	if status != http.StatusOK {
		assert.Equal(t, toolproxyapi.CodeInvalidToken, code)
	}
	return status
}

func TestController_RefusesTheTokensOfAnEndedWayAndOfNoOther(t *testing.T) {
	g := newControllerRig(t)
	ended, renewed, other := g.wayToken(t, "one"), g.wayToken(t, "one"), g.wayToken(t, "two")
	none, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	for _, token := range []string{ended, renewed, other, none} {
		require.Equal(t, http.StatusOK, g.statusOf(t, token))
	}

	g.mode.EndWay(g.sink.bot.UID, "one")
	g.mode.EndWay(g.sink.bot.UID, "one")
	g.mode.EndWay("uid-other", "two")

	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, ended))
	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, renewed), "each token of the way, not its last alone")
	assert.Equal(t, http.StatusOK, g.statusOf(t, other), "a run that goes on beside it keeps its way")
	assert.Equal(t, http.StatusOK, g.statusOf(t, none), "a token of no way is not a way's")
}

func TestController_ANameOpenedAgainTakesNoTokenOfBefore(t *testing.T) {
	g := newControllerRig(t)
	before := g.wayToken(t, "one")
	g.mode.EndWay(g.sink.bot.UID, "one")

	after := g.wayToken(t, "one")

	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, before))
	assert.Equal(t, http.StatusOK, g.statusOf(t, after))
}

func TestController_EndsEveryWayOfABot(t *testing.T) {
	g := newControllerRig(t)
	one, two := g.wayToken(t, "one"), g.wayToken(t, "two")

	g.mode.EndWays("uid-other")
	require.Equal(t, http.StatusOK, g.statusOf(t, one), "another bot's ways are its own")
	g.mode.EndWays(g.sink.bot.UID)

	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, one))
	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, two))
}

// A Controller made again holds no way, so it takes no token of one, whether it ended before or not.
func TestController_MadeAgainTakesNoTokenOfAWayFromBefore(t *testing.T) {
	g, again := newControllerRig(t), newControllerRig(t)
	key := newKey(t)
	for _, rig := range []*controllerRig{g, again} {
		// One key, so that what refuses the tokens is the way and not the signature.
		mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: rig.sink, SigningKey: key})
		require.NoError(t, err)
		server := httptest.NewServer(mode.Surface())
		t.Cleanup(server.Close)
		rig.mode, rig.server = mode, server
	}
	none, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	ended, open := g.wayToken(t, "one"), g.wayToken(t, "two")
	g.mode.EndWay(g.sink.bot.UID, "one")

	again.wayToken(t, "one")
	again.wayToken(t, "two")

	require.Equal(t, http.StatusOK, again.statusOf(t, none), "control: the key is the same")
	assert.Equal(t, http.StatusUnauthorized, again.statusOf(t, ended))
	assert.Equal(t, http.StatusUnauthorized, again.statusOf(t, open))
}

func TestController_BoundsTheWaysOfABotOpenAtATime(t *testing.T) {
	now := time.Now()
	sink := &memorySink{bot: toolproxy.Bot{Name: "ada", UID: "uid-ada"}}
	mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: sink, SigningKey: newKey(t), Now: func() time.Time { return now }})
	require.NoError(t, err)
	open := func(way string) error {
		_, _, err := mode.IssueOf(t.Context(), sink.bot, "hub", way, "")
		return err
	}
	for i := range 16 {
		require.NoError(t, open(fmt.Sprint("way-", i)))
	}

	require.ErrorIs(t, open("one-more"), toolproxy.ErrTooManyWays)
	require.NoError(t, open("way-0"), "a way that is open is kept open")
	mode.EndWay(sink.bot.UID, "way-1")
	require.NoError(t, open("one-more"), "a way ended leaves its place")

	now = now.Add(toolproxyapi.MaxTokenLife)
	for i := range 16 {
		require.NoError(t, open(fmt.Sprint("later-", i)), "a way whose tokens have expired leaves its place")
	}
}

func TestController_OpensNoWayOfABotTheSinkDoesNotHold(t *testing.T) {
	g := newControllerRig(t)

	_, _, err := g.mode.IssueOf(t.Context(), toolproxy.Bot{Name: "ada", UID: "uid-other"}, "hub", "one", "")

	require.ErrorIs(t, err, toolproxy.ErrUnknown)
}

// A call is let through by its head, and its body may come long after.
func TestController_MakesNoCallWhoseWayEndedBeforeItsBodyCame(t *testing.T) {
	for name, ends := range map[string]bool{"the way ended": true, "it did not": false} {
		t.Run(name, func(t *testing.T) {
			g := newControllerRig(t)
			body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"late"}}}`
			reader, writer := io.Pipe()
			r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, g.server.URL+toolproxyapi.ToolsPath+"hub", reader)
			require.NoError(t, err)
			r.Header.Set("Authorization", "Bearer "+g.wayToken(t, "one"))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept", "application/json, text/event-stream")
			answered := make(chan struct{})
			go func() {
				defer close(answered)
				response, err := http.DefaultClient.Do(r)
				if assert.NoError(t, err) {
					_ = response.Body.Close()
				}
			}()
			_, err = io.WriteString(writer, body[:1])
			require.NoError(t, err)
			require.Eventually(t, func() bool { return g.sink.listed.Load() > 1 }, 10*time.Second, time.Millisecond, "the call's head was not taken")

			if ends {
				g.mode.EndWay(g.sink.bot.UID, "one")
			}
			_, err = io.WriteString(writer, body[1:])
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			<-answered

			if ends {
				assert.Empty(t, g.sink.taken())
			} else {
				assert.Len(t, g.sink.taken(), 1)
			}
		})
	}
}

// endingSink ends its bot's way one while a call waits for the bot's task.
type endingSink struct {
	*memorySink
	end func()
}

func (s endingSink) AwaitTask(context.Context, toolproxy.Bot) error {
	s.end()
	return nil
}

func TestController_RefusesACallWhoseWayEndedWhileItWaited(t *testing.T) {
	g := newControllerRig(t)
	var mode *toolproxy.Controller
	sink := endingSink{memorySink: g.sink, end: func() { mode.EndWay(g.sink.bot.UID, "one") }}
	mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: sink, SigningKey: newKey(t)})
	require.NoError(t, err)
	server := httptest.NewServer(mode.Surface())
	t.Cleanup(server.Close)
	g.mode, g.server = mode, server
	ended, other := g.wayToken(t, "one"), g.wayToken(t, "two")

	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, ended))
	assert.Equal(t, http.StatusOK, g.statusOf(t, other))
}

// echo calls hub's echo under token, and answers what the call is told and whether as an error.
func (g *controllerRig) echo(t *testing.T, token string) (string, bool) {
	t.Helper()
	session, err := g.connect(t, "hub", token)
	require.NoError(t, err)
	got, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"text": "hi", "run": "said"}})
	require.NoError(t, err)
	require.Len(t, got.Content, 1)
	text, ok := got.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	return text.Text, got.IsError
}

func (g *controllerRig) runToken(t *testing.T, way, run string) string {
	t.Helper()
	token, _, err := g.mode.IssueOf(t.Context(), g.sink.bot, "hub", way, run)
	require.NoError(t, err)
	return token
}

func TestController_TellsTheSinkTheRunOfTheCallsWay(t *testing.T) {
	g := newControllerRig(t)
	one, two := g.runToken(t, "one", "run-1"), g.runToken(t, "two", "run-2")

	for _, token := range []string{one, two} {
		_, failed := g.echo(t, token)
		require.False(t, failed)
	}

	calls := g.sink.taken()
	require.Len(t, calls, 2)
	assert.Equal(t, []string{"run-1", "run-2"}, []string{calls[0].run, calls[1].run},
		"the run is the way's, whatever an argument says")
}

func TestController_PassesACallOfNoRunOnAsOneAfterARunWasNamed(t *testing.T) {
	g := newControllerRig(t)
	none, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	unnamed := g.runToken(t, "unnamed", "")
	g.runToken(t, "named", "run-1")

	for _, token := range []string{none, unnamed} {
		_, failed := g.echo(t, token)
		require.False(t, failed)
	}

	calls := g.sink.taken()
	require.Len(t, calls, 2)
	assert.Equal(t, []string{"", ""}, []string{calls[0].run, calls[1].run})
	assert.Equal(t, []bool{false, true}, []bool{calls[0].way, calls[1].way})
}

func TestController_KeepsAWayOfTheRunItWasOpenedFor(t *testing.T) {
	g := newControllerRig(t)
	g.runToken(t, "one", "run-1")

	for _, run := range []string{"run-2", ""} {
		_, _, err := g.mode.IssueOf(t.Context(), g.sink.bot, "hub", "one", run)
		require.ErrorIs(t, err, toolproxy.ErrOtherRun, run)
	}
	g.runToken(t, "one", "run-1")
}

func TestController_TellsTheRunABotIsAtByItsOpenWays(t *testing.T) {
	g := newControllerRig(t)
	uid := g.sink.bot.UID
	is := func(run string, ok bool, why string) {
		t.Helper()
		got, told := g.mode.RunOf(uid)
		assert.Equal(t, run, got, why)
		assert.Equal(t, ok, told, why)
	}

	is("", true, "no run was named yet")
	g.wayToken(t, "unnamed")
	is("", true, "nor is by a way of none")
	g.runToken(t, "one", "run-1")
	is("", false, "one of none and one named cannot be told apart")
	g.mode.EndWay(uid, "unnamed")
	is("run-1", true, "the one named")
	g.runToken(t, "two", "run-2")
	is("", false, "one of two cannot be told")
	g.mode.EndWay(uid, "one")
	is("run-2", true, "the one left")
	g.mode.EndWays(uid)
	is("", true, "garam judges a bot at none")
}

func TestController_IssuesByTheOneOpenWayAndKeepsItOpenNoLonger(t *testing.T) {
	g := newControllerRig(t)
	uid := g.sink.bot.UID
	refused := func(why string) {
		t.Helper()
		_, _, err := g.mode.IssueOpen(t.Context(), g.sink.bot, "hub")
		require.ErrorIs(t, err, toolproxy.ErrNoWay, why)
		assert.False(t, g.mode.AtWay(uid), why)
	}
	refused("no way was opened")
	g.wayToken(t, "one")
	assert.True(t, g.mode.AtWay(uid))

	g.ahead.Add(int64(toolproxyapi.MaxTokenLife / 4))
	token, life, err := g.mode.IssueOpen(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	assert.Equal(t, toolproxyapi.MaxTokenLife*3/4, life, "what is left of the way")
	assert.Equal(t, http.StatusOK, g.statusOf(t, token))

	g.wayToken(t, "two")
	refused("whose run it is of cannot be told")
	g.mode.EndWay(uid, "two")
	g.ahead.Add(int64(toolproxyapi.MaxTokenLife * 3 / 4))
	refused("the way was kept open by its own tokens alone")

	g.wayToken(t, "one")
	token, _, err = g.mode.IssueOpen(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	g.mode.EndWay(uid, "one")
	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, token), "it ends with its way")
	refused("the way ended")
}

func TestController_EndsTheWaysOfARunAndNoOther(t *testing.T) {
	g := newControllerRig(t)
	of := func(way, run string) string {
		token, _, err := g.mode.IssueOf(t.Context(), g.sink.bot, "hub", way, run)
		require.NoError(t, err)
		return token
	}
	one, again, two := of("one", "run-1"), of("again", "run-1"), of("two", "run-2")

	assert.False(t, g.mode.EndRun("uid-other", "run-1"), "another bot has no such run")
	assert.False(t, g.mode.EndRun(g.sink.bot.UID, "run-3"))
	assert.True(t, g.mode.EndRun(g.sink.bot.UID, "run-1"))
	assert.False(t, g.mode.EndRun(g.sink.bot.UID, "run-1"), "it has ended")

	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, one))
	assert.Equal(t, http.StatusUnauthorized, g.statusOf(t, again))
	assert.Equal(t, http.StatusOK, g.statusOf(t, two))
}
