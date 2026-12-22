package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	interface8 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"

	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// taskDeclarations is a declarations domain that has read, or not, and holds the Bots it applied.
type taskDeclarations struct {
	declaration.Service
	unread  bool
	applied map[string]declaration.AppliedBot
}

func (d *taskDeclarations) Status() (declaration.Status, bool) {
	return declaration.Status{}, !d.unread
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

func (noDelegation) Exchange(context.Context, string, any, string, string, []string) (machinetoken.Delegated, error) {
	return machinetoken.Delegated{}, assert.AnError
}

// started is the task tools as a start of the connector binds them.
func started(t *testing.T, declarations declaration.Service, bots workspaceaccess.Bots) *taskTools {
	t.Helper()
	tasks := &taskTools{}
	require.NoError(t, tasks.bind(bottasks.Config{
		Bots:       hubBots{record: clusterRecord, declarations: declarations, bots: bots},
		Delegation: noDelegation{}, Garam: "https://garam.invalid/api", HTTP: http.DefaultClient,
	}, slog.New(slog.DiscardHandler)))
	return tasks
}

// listed is the relayed surface's answer to a tools/list under token.
func listed(t *testing.T, tasks *taskTools, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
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
		brokerBot: {UID: brokerBotUID, ControllerTools: []string{bottasks.Tool}},
	}}
}

var mira = workspaceaccess.Bot{Namespace: brokerBotNamespace, Name: brokerBot}

func TestTaskTools_ServeTheHubEntryOfADeclaredBotAlone(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	served := func(uid string) []string {
		names, err := tasks.Served(t.Context(), mira, uid, []string{bottasks.Tool, "mail"})
		require.NoError(t, err)
		return names
	}
	assert.Equal(t, []string{bottasks.Tool}, served(brokerBotUID))
	assert.Empty(t, served("made-again"))

	declarations.unread = true
	assert.Empty(t, served(brokerBotUID), "a Bot not yet read is served none, and nothing fails")
	declarations.unread = false

	held := bots.held[brokerBot]
	for name, change := range map[string]func(){
		"no declaration held": func() { delete(declarations.applied, brokerBot) },
		"the Bot gone":        func() { delete(bots.held, brokerBot) },
		"the entry dropped":   func() { bots.held[brokerBot] = workspaceaccess.Declared{UID: brokerBotUID} },
	} {
		applied := declarations.applied[brokerBot]
		change()
		assert.Empty(t, served(brokerBotUID), name)
		declarations.applied[brokerBot], bots.held[brokerBot] = applied, held
	}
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

// A Bot served nothing for want of the declarations is unread for the whole of its renewal, the tokens
// call after the workspace read included.
func TestTaskTools_SayABotTheyCannotYetReadIsUnread(t *testing.T) {
	declarations, bots := declaredMira()
	tasks := started(t, declarations, bots)
	unread := func(declared ...string) bool { return tasks.Unread(t.Context(), mira, brokerBotUID, declared) }
	assert.False(t, unread(bottasks.Tool))

	declarations.unread = true
	assert.True(t, unread(bottasks.Tool))
	assert.False(t, unread("mail"), "a Bot with no task tools waits for nothing here")
	_, err := tasks.Served(t.Context(), mira, brokerBotUID, []string{bottasks.Tool})
	require.NoError(t, err)
	declarations.unread = false
	assert.True(t, unread(bottasks.Tool), "the read between the two calls of one renewal is not missed")

	assert.False(t, started(t, declarations, bots).Unread(t.Context(), mira, brokerBotUID, []string{bottasks.Tool}))
}
