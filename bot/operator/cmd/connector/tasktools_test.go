package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	interface8 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
	"github.com/garamsh/garam/bot/operator/internal/bodytoken"
	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/operator/internal/runstate"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// taskDeclarations is a declarations domain that has read, or not, and holds the Bots it applied.
type taskDeclarations struct {
	declaration.Service
	unread  bool
	applied map[string]declaration.AppliedBot
	// declared names the Bots a declaration held names that no pass has found applied.
	declared map[string]bool
}

func (d *taskDeclarations) Declares(_, name string) bool { return d.declared[name] }

func (d *taskDeclarations) Status() (declaration.Status, bool) {
	return declaration.Status{}, !d.unread
}

func (d *taskDeclarations) Names() declaration.Names {
	return declaration.Names{Organization: "Acme", Cluster: "seoul"}
}

func (d *taskDeclarations) Bot(_, name string) (declaration.AppliedBot, bool) {
	applied, ok := d.applied[name]
	return applied, ok
}

// taskBots is the cluster's Bots by name.
type taskBots struct {
	workspaceaccess.Bots
	held map[string]workspaceaccess.Declared
}

func (b taskBots) Bot(_ context.Context, bot workspaceaccess.Bot) (workspaceaccess.Declared, bool, error) {
	declared, ok := b.held[bot.Name]
	return declared, ok, nil
}

type noDelegation struct{}

func (noDelegation) Exchange(
	context.Context, string, string, any, string, string, []string,
) (machinetoken.Delegated, error) {
	return machinetoken.Delegated{}, assert.AnError
}

// garamsWord is garam's word on the runs, by their name. One it does not hold stands.
type garamsWord map[string]bool

func (g garamsWord) State(_ context.Context, bot, run string) (runstate.State, error) {
	over := g[run]
	return runstate.State{Stands: bot == "grn:acme/iam/bot/"+brokerDeclaration && !over}, nil
}

// runsBy is what the task tools ask of the runs, at garam's word.
func runsBy(garam runstate.Garam) runstate.Config {
	return runstate.Config{Garam: garam, Stop: func(context.Context, runstate.Bot, func() bool) error { return nil }}
}

// started is the task tools as a start of the connector binds them.
func started(t *testing.T, declarations declaration.Service, bots workspaceaccess.Bots) *taskTools {
	t.Helper()
	return startedBy(t, declarations, bots, garamsWord{})
}

func startedBy(
	t *testing.T, declarations declaration.Service, bots workspaceaccess.Bots, garam runstate.Garam,
) *taskTools {
	t.Helper()
	tasks := &taskTools{}
	require.NoError(t, tasks.bind(bottasks.Config{
		Bots:       hubBots{record: clusterRecord, declarations: declarations, bots: bots},
		Delegation: noDelegation{}, Garam: "https://garam.invalid/api", HTTP: http.DefaultClient,
	}, runsBy(garam), slog.New(slog.DiscardHandler)))
	return tasks
}

// listed is the relayed surface's answer to a tools/list under token.
func listed(t *testing.T, tasks *taskTools, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	return asked(t, tasks, path, token, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
}

// asked is the relayed surface's answer to body under token.
func asked(t *testing.T, tasks *taskTools, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Garam-Bot", "another")
	answer := httptest.NewRecorder()
	tasks.relayed().ServeHTTP(answer, req)
	return answer
}

func declaredMira() (*taskDeclarations, taskBots) {
	return &taskDeclarations{applied: map[string]declaration.AppliedBot{
		brokerBot: {DeclarationID: brokerDeclaration, UID: brokerBotUID},
	}}, taskBots{held: map[string]workspaceaccess.Declared{
		brokerBot: {UID: brokerBotUID, Role: "release manager"},
	}}
}

var mira = workspaceaccess.Bot{Namespace: brokerBotNamespace, Name: brokerBot}

func TestTaskTools_ServeTheHubEntryOfEveryDeclaredBot(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	served := func(uid string) []string {
		names, err := tasks.Served(t.Context(), mira, uid)
		require.NoError(t, err)
		return names
	}
	assert.Equal(t, []string{bottasks.Tool}, served(brokerBotUID), "a Bot that declares no tool is served it")
	assert.Equal(t, []string{bottasks.Tool}, tasks.Reserved())
	assert.Empty(t, served("made-again"))

	declarations.unread = true
	assert.Empty(t, served(brokerBotUID), "a Bot not yet read is served none, and nothing fails")
	declarations.unread = false

	held := bots.held[brokerBot]
	for name, change := range map[string]func(){
		"no declaration held": func() { delete(declarations.applied, brokerBot) },
		"the Bot gone":        func() { delete(bots.held, brokerBot) },
	} {
		applied := declarations.applied[brokerBot]
		change()
		assert.Empty(t, served(brokerBotUID), name)
		declarations.applied[brokerBot], bots.held[brokerBot] = applied, held
	}
}

// A connector with no garam serves no entry and reserves no name.
func TestTaskTools_WithoutGaramServeAndReserveNothing(t *testing.T) {
	tasks := &taskTools{}

	names, err := tasks.Served(t.Context(), mira, brokerBotUID)

	require.NoError(t, err)
	assert.Empty(t, names)
	assert.Empty(t, tasks.Reserved())
}

func TestTaskTools_TellTheBotWhoItIsAsTheServersInstructions(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	token, err := tasks.ControllerToken(t.Context(), mira, brokerBotUID, bottasks.Tool)
	require.NoError(t, err)
	initialize := func() string {
		answer := asked(t, tasks, interface8.ControllerPath+bottasks.Tool, token.Token,
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",`+
				`"capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
		require.Equal(t, http.StatusOK, answer.Code, answer.Body.String())
		return answer.Body.String()
	}

	said := initialize()

	for _, value := range []string{
		brokerBot, "release manager", "Acme", "the bot cluster seoul", "list_tasks", "no tool that makes a new bot",
	} {
		assert.Contains(t, said, value)
	}
	assert.NotContains(t, said, "garam.invalid", "no address of the server")
	assert.NotContains(t, said, token.Token)

	bots.held[brokerBot] = workspaceaccess.Declared{UID: brokerBotUID, Role: "scribe"}
	assert.Contains(t, initialize(), "scribe", "a changed role is told from the next initialize")
}

func TestTaskTools_TakeATokenOfTheBotAtTheRelayedPathAndSurviveARestart(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	token, err := tasks.ControllerToken(t.Context(), mira, brokerBotUID, bottasks.Tool)
	require.NoError(t, err)
	assert.Equal(t, int64(600), token.ExpiresIn)
	path := interface8.ControllerPath + bottasks.Tool

	answer := listed(t, tasks, path, token.Token)
	require.Equal(t, http.StatusOK, answer.Code, answer.Body.String())
	for _, name := range []string{"list_tasks", "send_mail", "edit_node", "comment_on_page"} {
		assert.Contains(t, answer.Body.String(), `"name":"`+name+`"`)
	}
	// name_work is a PC's to serve: the connector does not list it.
	listedHere := slices.DeleteFunc(slices.Clone(harnesscontext.AlwaysLoaded), func(name string) bool {
		return name == hubtool.NameWork
	})
	assert.ElementsMatch(t, listedHere, alwaysLoaded(t, answer.Body.String()),
		"the tools a harness that searches is sent all the same (bot ADR 0111)")
	assert.Contains(t, alwaysLoaded(t, answer.Body.String()), hubtool.AskInChat,
		"a bot asks a person to choose without searching for the tool (bot ADR 0134)")
	for _, other := range []string{"/", interface8.ControllerPath + "mail", interface8.ToolsPath + bottasks.Tool} {
		assert.Equal(t, http.StatusNotFound, listed(t, tasks, other, token.Token).Code, other)
	}

	restarted := started(t, declarations, bots)
	assert.Equal(t, http.StatusServiceUnavailable, listed(t, restarted, path, token.Token).Code,
		"a token from before the start is asked to try again")
	again, err := restarted.ControllerToken(t.Context(), mira, brokerBotUID, bottasks.Tool)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, listed(t, restarted, path, again.Token).Code)

	delete(declarations.applied, brokerBot)
	assert.Equal(t, http.StatusForbidden, listed(t, restarted, path, again.Token).Code,
		"a token left of a Bot removed is refused at once")
}

func TestTaskTools_TakeAWaysTokenUntilTheWayEnds(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	path := interface8.ControllerPath + bottasks.Tool
	of := func(tasks *taskTools, way string) string {
		token, err := tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, way, "")
		require.NoError(t, err)
		assert.Equal(t, int64(600), token.ExpiresIn)
		return token.Token
	}
	one, two := of(tasks, "one"), of(tasks, "two")
	require.Equal(t, http.StatusOK, listed(t, tasks, path, one).Code)

	tasks.EndWay(brokerBotUID, "one")
	assert.Equal(t, http.StatusUnauthorized, listed(t, tasks, path, one).Code)
	assert.Equal(t, http.StatusOK, listed(t, tasks, path, two).Code, "the run beside it goes on")

	restarted := started(t, declarations, bots)
	of(restarted, "one")
	assert.NotEqual(t, http.StatusOK, listed(t, restarted, path, one).Code, "a start revives no way that ended")

	tasks.EndWays(brokerBotUID)
	assert.Equal(t, http.StatusUnauthorized, listed(t, tasks, path, two).Code)
}

func TestTaskTools_TellTheRunABotIsAt(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	run, ok := tasks.RunOf(brokerBotUID)
	assert.True(t, ok && run == "", "no run was named yet")

	_, err := tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "one", "run-1")
	require.NoError(t, err)
	run, ok = tasks.RunOf(brokerBotUID)
	assert.True(t, ok)
	assert.Equal(t, "run-1", run)
	_, err = tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "one", "run-2")
	require.ErrorIs(t, err, workspaceaccess.ErrOtherRun)

	_, err = tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "two", "")
	require.NoError(t, err)
	_, ok = tasks.RunOf(brokerBotUID)
	assert.False(t, ok, "a run named and one that is not are open at once")

	tasks.EndWays(brokerBotUID)
	run, ok = tasks.RunOf(brokerBotUID)
	assert.True(t, ok && run == "", "garam judges a bot at no run")
	_, ok = (&taskTools{}).RunOf(brokerBotUID)
	assert.True(t, ok, "a connector with no garam names no run")
}

// gatewaysHold are gateways that hold tokens of a run that ended for as long as still.
type gatewaysHold struct {
	still time.Duration
	// told are the runs the Bot was at as each end was told.
	told  []string
	runOf func(uid string) (string, bool)
}

func (g *gatewaysHold) Discard(uid string) {
	run, _ := g.runOf(uid)
	g.told = append(g.told, uid+" at "+run)
}

func (g *gatewaysHold) Wait(context.Context, string) time.Duration { return g.still }

func TestTaskTools_OpenNoWayWhileAGatewayMaySendATokenOfTheRunBefore(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	gateways := &gatewaysHold{runOf: tasks.RunOf}
	tasks.gateways = gateways
	_, err := tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "one", "run-1")
	require.NoError(t, err)

	tasks.EndWay(brokerBotUID, "one")
	gateways.still = 40 * time.Second
	_, err = tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "two", "run-2")

	later, ok := errors.AsType[workspaceaccess.RetryError](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, 40*time.Second, later.Wait)
	run, _ := tasks.RunOf(brokerBotUID)
	assert.Empty(t, run, "a way refused is open")

	gateways.still = 0
	_, err = tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "two", "run-2")
	require.NoError(t, err)
	tasks.EndWays(brokerBotUID)
	// A token asked for once the gateways are told is of no run that ended.
	assert.Equal(t, []string{brokerBotUID + " at ", brokerBotUID + " at "}, gateways.told)
}

// A run garam ended has nothing of it taken any more, in its way or by a gateway, and no way again.
func TestTaskTools_EndARunThatDoesNotStand(t *testing.T) {
	declarations, bots := declaredMira()
	over := garamsWord{}
	tasks := startedBy(t, declarations, bots, over)
	gateways := &gatewaysHold{runOf: tasks.RunOf}
	tasks.gateways = gateways
	assert.False(t, tasks.Stands(t.Context(), brokerBotUID, "run-1"), "no way of the Bot was opened here")
	way := func(name, run string) (string, error) {
		token, err := tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, name, run)
		return token.Token, err
	}
	token, err := way("one", "run-1")
	require.NoError(t, err)
	path := interface8.ControllerPath + bottasks.Tool
	assert.True(t, tasks.Stands(t.Context(), brokerBotUID, "run-1"))
	tasks.Held(t.Context(), brokerBotUID, "run-1", time.Now().Add(time.Minute))
	tasks.Held(t.Context(), "another-uid", "run-1", time.Now().Add(time.Minute))
	assert.Equal(t, http.StatusOK, listed(t, tasks, path, token).Code)
	tasks.EndWay(brokerBotUID, "one")
	gateways.told = nil

	token, err = way("two", "run-2")
	require.NoError(t, err)
	over["run-2"] = true
	assert.False(t, tasks.Stands(t.Context(), brokerBotUID, "run-2"))
	assert.Equal(t, http.StatusUnauthorized, listed(t, tasks, path, token).Code)
	assert.Equal(t, []string{brokerBotUID + " at "}, gateways.told)
	_, ok := tasks.RunOf(brokerBotUID)
	assert.False(t, ok, "its processes may go on, and ask for tokens as of no run")
	_, err = way("three", "run-2")
	require.ErrorIs(t, err, workspaceaccess.ErrRunOver)
	assert.Len(t, gateways.told, 1, "no way was opened, to be ended")
	_, ok = tasks.RunOf(brokerBotUID)
	assert.False(t, ok, "a way refused ends nothing")

	for name, ends := range map[string]func(){
		"its process ends the way":  func() { tasks.EndWay(brokerBotUID, "two") },
		"a process starts again":    func() { tasks.EndWays(brokerBotUID) },
		"its process begins a next": func() { _, err := way("next", "run-9"); require.NoError(t, err) },
	} {
		tasks.EndWays(brokerBotUID)
		_, err = way("over", "run-"+name)
		require.NoError(t, err)
		over["run-"+name] = true
		assert.False(t, tasks.Stands(t.Context(), brokerBotUID, "run-"+name))
		_, ok = tasks.RunOf(brokerBotUID)
		assert.False(t, ok, name)
		ends()
		_, ok = tasks.RunOf(brokerBotUID)
		assert.True(t, ok, name)
	}
}

// askedBots are Bots that do meanwhile, once, as they are asked for one.
type askedBots struct {
	workspaceaccess.Bots
	meanwhile func()
}

func (b *askedBots) Bot(ctx context.Context, bot workspaceaccess.Bot) (workspaceaccess.Declared, bool, error) {
	if do := b.meanwhile; do != nil {
		b.meanwhile = nil
		do()
	}
	return b.Bots.Bot(ctx, bot)
}

// boundRun is garam's word that each run stands and may use what it allows.
type boundRun hubtool.Allow

func (b boundRun) State(context.Context, string, string) (runstate.State, error) {
	allow := hubtool.Allow(b)
	return runstate.State{Stands: true, Allow: &allow}, nil
}

func TestTaskTools_ListARunWhatGaramSaysItMayUse(t *testing.T) {
	declarations, declared := declaredMira()
	tasks := startedBy(t, declarations, declared, boundRun{Tools: []string{hubtool.ListInbox}})
	token, err := tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "one", "run-1")
	require.NoError(t, err)

	said := listed(t, tasks, interface8.ControllerPath+bottasks.Tool, token.Token).Body.String()

	assert.Contains(t, said, `"name":"`+hubtool.ListInbox+`"`)
	assert.NotContains(t, said, hubtool.SendMail)
	_, err = tasks.allow(t.Context(), "another-uid", "run-1")
	assert.ErrorIs(t, err, runstate.ErrUnsaid, "no way of it was opened here")
}

// A way that was being opened as garam said that its run ended is ended with it.
func TestTaskTools_LeaveNoWayOpenOfARunThatEndedMeanwhile(t *testing.T) {
	declarations, declared := declaredMira()
	over := garamsWord{"run-1": true}
	bots := &askedBots{Bots: declared}
	tasks := startedBy(t, declarations, bots, over)
	gateways := &gatewaysHold{runOf: tasks.RunOf}
	tasks.gateways = gateways
	bots.meanwhile = func() {
		bot := runstate.Bot{UID: brokerBotUID, GRN: "grn:acme/iam/bot/" + brokerDeclaration}
		assert.False(t, tasks.runs.Stands(t.Context(), bot, "run-1"))
		gateways.told = nil
	}

	token, err := tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "one", "run-1")

	require.ErrorIs(t, err, workspaceaccess.ErrRunOver)
	assert.Empty(t, token.Token)
	assert.False(t, tasks.AtWay(brokerBotUID))
	assert.Equal(t, []string{brokerBotUID + " at "}, gateways.told)
}

func TestTaskTools_IssueByTheWayABotHasOpenAndOpenNone(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	open := func() (string, error) {
		token, err := tasks.OpenWayToken(t.Context(), mira, brokerBotUID, bottasks.Tool)
		return token.Token, err
	}
	_, err := open()
	require.ErrorIs(t, err, bodytoken.ErrNoWay)
	assert.False(t, tasks.AtWay(brokerBotUID))

	_, err = tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "one", "run-1")
	require.NoError(t, err)
	assert.True(t, tasks.AtWay(brokerBotUID))
	token, err := open()
	require.NoError(t, err)
	path := interface8.ControllerPath + bottasks.Tool
	assert.Equal(t, http.StatusOK, listed(t, tasks, path, token).Code)

	tasks.EndWay(brokerBotUID, "one")
	assert.Equal(t, http.StatusUnauthorized, listed(t, tasks, path, token).Code)
	_, err = open()
	require.ErrorIs(t, err, bodytoken.ErrNoWay)
	assert.False(t, (&taskTools{}).AtWay(brokerBotUID), "a connector with no garam has no way")
}

func TestTaskTools_AskABotWithTooManyWaysToTryAgain(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	var err error
	for i := 0; err == nil && i < 100; i++ {
		_, err = tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, fmt.Sprint("way-", i), "")
	}

	later, ok := errors.AsType[workspaceaccess.RetryError](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, time.Minute, later.Wait)
}

// A connector with no garam has no way to open, and none to end.
func TestTaskTools_WithoutGaramOpenNoWay(t *testing.T) {
	tasks := &taskTools{}

	_, err := tasks.WayToken(t.Context(), mira, brokerBotUID, bottasks.Tool, "one", "")

	require.Error(t, err)
	tasks.EndWay(brokerBotUID, "one")
	tasks.EndWays(brokerBotUID)
}

// alwaysLoaded are the names of a tools/list answer's tools that ask to be sent with every request.
func alwaysLoaded(t *testing.T, answer string) []string {
	t.Helper()
	var body struct {
		Result struct {
			Tools []struct {
				Name string         `json:"name"`
				Meta map[string]any `json:"_meta"`
			} `json:"tools"`
		} `json:"result"`
	}
	for line := range strings.Lines(answer) {
		if data := strings.TrimPrefix(strings.TrimSpace(line), "data: "); strings.HasPrefix(data, "{") {
			require.NoError(t, json.Unmarshal([]byte(data), &body))
		}
	}
	require.NotEmpty(t, body.Result.Tools, answer)
	var names []string
	for _, tool := range body.Result.Tools {
		if tool.Meta["anthropic/alwaysLoad"] == true {
			names = append(names, tool.Name)
		}
	}
	return names
}

// A Bot served nothing for want of the declarations is unread for the whole of its renewal, the tokens
// call after the workspace read included.
func TestTaskTools_SayABotTheyCannotYetReadIsUnread(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	unread := func() bool { return tasks.Unread(t.Context(), mira, brokerBotUID) }
	assert.False(t, unread())

	declarations.unread = true
	assert.True(t, unread())
	_, err := tasks.Served(t.Context(), mira, brokerBotUID)
	require.NoError(t, err)
	declarations.unread = false
	assert.True(t, unread(), "the read between the two calls of one renewal is not missed")

	assert.False(t, started(t, declarations, bots).Unread(t.Context(), mira, brokerBotUID))
}

// A workspace builds its session's tools once, so a Bot asked about before it is applied is named the
// entry and its session tokens wait, rather than open a session that never has it.
func TestTaskTools_HoldTheTokensOfADeclaredBotUntilItIsApplied(t *testing.T) {
	declarations, bots := declaredMira()
	applied := declarations.applied[brokerBot]
	delete(declarations.applied, brokerBot)
	declarations.declared = map[string]bool{brokerBot: true}
	tasks := started(t, declarations, bots)
	served := func() []string {
		names, err := tasks.Served(t.Context(), mira, brokerBotUID)
		require.NoError(t, err)
		return names
	}

	assert.Equal(t, []string{bottasks.Tool}, served())
	_, err := tasks.ControllerToken(t.Context(), mira, brokerBotUID, bottasks.Tool)
	require.ErrorIs(t, err, workspaceaccess.ErrToolsNotKnown)

	declarations.applied[brokerBot] = applied
	assert.Equal(t, []string{bottasks.Tool}, served())
	token, err := tasks.ControllerToken(t.Context(), mira, brokerBotUID, bottasks.Tool)
	require.NoError(t, err)
	assert.NotEmpty(t, token.Token)
}

// A Bot garam did not declare is served none, waits for nothing, and is logged once.
func TestTaskTools_ServeABotWrittenByHandNoneAndSaySoOnce(t *testing.T) {
	declarations, bots := declaredMira()
	delete(declarations.applied, brokerBot)
	var logged strings.Builder
	tasks := &taskTools{}
	require.NoError(t, tasks.bind(bottasks.Config{
		Bots:       hubBots{record: clusterRecord, declarations: declarations, bots: bots},
		Delegation: noDelegation{}, Garam: "https://garam.invalid/api", HTTP: http.DefaultClient,
	}, runsBy(garamsWord{}), slog.New(slog.NewTextHandler(&logged, nil))))

	for range 2 {
		names, err := tasks.Served(t.Context(), mira, brokerBotUID)
		require.NoError(t, err)
		assert.Empty(t, names)
	}

	assert.False(t, tasks.Unread(t.Context(), mira, brokerBotUID))
	assert.Equal(t, 1, strings.Count(logged.String(), "level=INFO msg=\"the Bot is answered no garam tools\""))
}
