package workspaceaccess_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const waysPath = mainPath + access.WaysSuffix

// waysHarness serves entries to a Bot that declares the tool proxy's tool too.
func waysHarness(t *testing.T, entries *controllers) (*process, workspaceaccess.Declared) {
	t.Helper()
	h := newHarness(t, options{controllers: entries})
	declared := h.bot()
	declared.Tools = []string{githubTool, taskEntry}
	h.namespaces.mu.Lock()
	h.namespaces.bots[workspaceaccess.Bot{Namespace: watched, Name: mira}] = declared
	h.namespaces.mu.Unlock()
	p := h.instance(declared)
	p.running()
	return p, declared
}

func sessionTokensOf(t *testing.T, a answered) access.SessionTokens {
	t.Helper()
	require.Equal(t, http.StatusOK, a.status, a.raw)
	var tokens access.SessionTokens
	require.NoError(t, json.Unmarshal([]byte(a.raw), &tokens))
	return tokens
}

func TestWays_AnswerTheWaysTokenOfEachControllerModeToolAlone(t *testing.T) {
	entries := &controllers{served: []string{taskEntry}}
	p, declared := waysHarness(t, entries)

	tokens := sessionTokensOf(t, p.call(http.MethodPut, waysPath+"/run-1", nil))

	assert.Equal(t, access.SessionTokens{Tools: map[string]access.Token{
		taskEntry: {Token: "token-of-hub-of-run-1", ExpiresIn: 600},
	}}, tokens, "no model key, and no token of a tool the tool proxy serves")
	assert.Equal(t, []string{mira + "/" + declared.UID + "/hub/run-1"}, entries.issued)
}

func TestWays_StandAShortWhileWhereAControllerModeToolCannotYetBeSaidServed(t *testing.T) {
	entries := &controllers{served: []string{taskEntry}, unread: true}
	p, _ := waysHarness(t, entries)

	tokens := sessionTokensOf(t, p.call(http.MethodPut, waysPath+"/run-1", nil))

	assert.LessOrEqual(t, tokens.Tools[taskEntry].ExpiresIn, int64(90))
}

func TestWays_EndTheNamedOneOrEveryOneOfTheCallingBot(t *testing.T) {
	entries := &controllers{served: []string{taskEntry}}
	p, declared := waysHarness(t, entries)

	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath+"/run-1", nil).status)
	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath+"/run-1", nil).status)
	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath, nil).status)

	assert.Equal(t, []string{declared.UID + "/run-1", declared.UID + "/run-1", declared.UID + "/*"}, entries.ended)
}

func TestWays_RefuseANameThatIsNone(t *testing.T) {
	entries := &controllers{served: []string{taskEntry}}
	p, _ := waysHarness(t, entries)

	for _, name := range []string{"run_1", "a.b", strings.Repeat("a", access.MaxWay+1)} {
		for _, method := range []string{http.MethodPut, http.MethodDelete} {
			answer := p.call(method, waysPath+"/"+name, nil)
			assert.Equal(t, http.StatusBadRequest, answer.status, "%s %s", method, name)
			assert.Equal(t, access.CodeInvalid, answer.code, "%s %s", method, name)
		}
	}

	assert.Empty(t, entries.issued)
	assert.Empty(t, entries.ended)
}

// No limit keeps a way open: an end is taken from a Bot past its limit, which opens none.
func TestWays_AreEndedPastTheBotsLimit(t *testing.T) {
	entries := &controllers{served: []string{taskEntry}}
	p, _ := waysHarness(t, entries)
	for range 19 { // the Bot's burst, less the acquire (LIMIT-1)
		require.Equal(t, http.StatusOK, p.call(http.MethodPut, waysPath+"/run-1", nil).status)
	}

	assert.Equal(t, http.StatusTooManyRequests, p.call(http.MethodPut, waysPath+"/run-1", nil).status)
	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath+"/run-1", nil).status)
	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath, nil).status)
}

func TestWays_SayWhenToAskAgainWhereTheBotHasTooManyOpen(t *testing.T) {
	entries := &controllers{
		served: []string{taskEntry},
		wayErr: workspaceaccess.RetryError{Err: errors.New("too many ways"), Wait: time.Minute},
	}
	p, _ := waysHarness(t, entries)

	answer := p.call(http.MethodPut, waysPath+"/run-1", nil)

	assert.Equal(t, http.StatusServiceUnavailable, answer.status)
	assert.Equal(t, "60", answer.header.Get("Retry-After"))
}

func TestWays_OfAPlaceThatServesNoControllerModeToolAreEmpty(t *testing.T) {
	h := newHarness(t, options{})
	p := h.instance(h.bot())
	require.Equal(t, http.StatusNotFound, p.call(http.MethodPut, waysPath+"/run-1", nil).status, "no workspace yet")
	p.running()

	assert.Empty(t, sessionTokensOf(t, p.call(http.MethodPut, waysPath+"/run-1", nil)).Tools)
	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath+"/run-1", nil).status)
}

func TestWays_AreOpenedForTheRunTheBodyNames(t *testing.T) {
	entries := &controllers{served: []string{taskEntry}}
	p, declared := waysHarness(t, entries)
	open := func(body any) answered { return p.call(http.MethodPut, waysPath+"/one", body) }

	require.Equal(t, http.StatusOK, open(access.WayRequest{Run: oneRun}).status)
	require.Equal(t, http.StatusOK, open(access.WayRequest{}).status)
	assert.Equal(t, []string{mira + "/" + declared.UID + "/hub/one/run-1", mira + "/" + declared.UID + "/hub/one"}, entries.issued)

	for name, body := range map[string]any{
		"a name that is no run's":   access.WayRequest{Run: "run 1"},
		"a member it does not know": map[string]string{"run": oneRun, "bot": "ada"},
	} {
		assert.Equal(t, http.StatusBadRequest, open(body).status, name)
	}
	entries.wayErr = workspaceaccess.ErrOtherRun
	assert.Equal(t, access.CodeInvalid, open(access.WayRequest{Run: "run-2"}).code, "a way stays of its run")
	entries.wayErr = workspaceaccess.ErrRunOver
	over := open(access.WayRequest{Run: "run-2"})
	assert.Equal(t, http.StatusConflict, over.status)
	assert.Equal(t, access.CodeRunOver, over.code)
}
