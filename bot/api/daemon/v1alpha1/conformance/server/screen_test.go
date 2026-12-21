//go:build conformance

package server

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// since0250 skips a test of release 0.25.0 against a daemon that serves an earlier one.
func since0250(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 25) {
				t.Skipf("the daemon serves %s %s, before 0.25.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

// screenBot places a Bot that declares an enabled browser target, and answers its name.
func screenBot(t *testing.T) string {
	t.Helper()
	name := unique("screen")
	put := api(t, http.MethodPut, "/objects/Bot/"+name, []byte(fmt.Sprintf(
		`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":%q},`+
			`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},`+
			`"screenTargets":[{"kind":"browser","hosts":[{"host":"example.com"}],"enabled":true}]}}`, name)))
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, put.status, put.raw)
	return name
}

// forbiddenScreenBot places a Bot that declares an enabled browser target and whose declaration carries the
// place's decision forbidding it, and answers its name.
func forbiddenScreenBot(t *testing.T) string {
	t.Helper()
	name := unique("forbidden")
	put := api(t, http.MethodPut, "/objects/Bot/"+name, []byte(fmt.Sprintf(
		`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":%q,"annotations":{%q:"mail, %s"}},`+
			`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},`+
			`"screenTargets":[{"kind":"browser","hosts":[{"host":"example.com"}],"enabled":true}]}}`,
		name, v1alpha1.ForbidAnnotation, v1alpha1.ScreenConnector)))
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, put.status, put.raw)
	return name
}

func screenPath(bot, rest string) string { return "/objects/Bot/" + bot + "/screen" + rest }

// screenAreTheOwnersAlone holds SCREEN-2: an admitted peer that is not the place owner's is refused
// each screen route, while the owner's account is answered.
func screenAreTheOwnersAlone(t *testing.T) {
	var controller struct {
		Socket string `json:"socket"`
		Owner  int    `json:"owner"`
	}
	require.NoError(t, json.Unmarshal(run(t, "controller-socket"), &controller))
	assert.NotEqual(t, os.Getuid(), controller.Owner)
	bot := screenBot(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, screenPath(bot, "")},
		{http.MethodGet, screenPath(bot, "/browser/frames")},
		{http.MethodPost, screenPath(bot, "/browser/takeover")},
		{http.MethodPost, screenPath(bot, "/browser/handback")},
		{http.MethodPost, screenPath(bot, "/browser/input")},
		{http.MethodPost, screenPath(bot, "/browser/clear-profile")},
		{http.MethodPost, screenPath(bot, "/confirm-task")},
	} {
		got := do(t, controller.Socket, route.method, v1alpha1.Prefix+route.path, []byte(`{"type":"click"}`))
		assert.Equal(t, http.StatusForbidden, got.status, "SCREEN-2: %s %s: %s", route.method, route.path, got.raw)
		assert.Equal(t, v1alpha1.ErrScreenForbidden, got.code, "SCREEN-2: %s", route.path)
	}
	// Control: the owner is not refused as a peer that is not one is, and the other account's attempt held nothing.
	owner := api(t, http.MethodGet, screenPath(bot, ""), nil)
	require.Equal(t, http.StatusOK, owner.status, owner.raw)
	var list v1alpha1.ScreenTargets
	owner.unmarshal(t, &list)
	assert.Equal(t, []v1alpha1.ScreenTarget{{Target: "browser", State: list.Targets[0].State, Held: false}}, list.Targets)
}

// screenRefusals holds SCREEN-1's 404s and the refusals of SCREEN-4, SCREEN-5 and SCREEN-7.
func screenRefusals(t *testing.T) {
	missing := api(t, http.MethodGet, screenPath(unique("missing"), ""), nil)
	assert.Equal(t, http.StatusNotFound, missing.status, missing.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, missing.code)

	plain := unique("plain")
	putBot(t, plain, "")
	none := api(t, http.MethodGet, screenPath(plain, ""), nil)
	require.Equal(t, http.StatusOK, none.status, none.raw)
	var list v1alpha1.ScreenTargets
	none.unmarshal(t, &list)
	assert.Empty(t, list.Targets, "SCREEN-1: a Bot that declares none")
	assert.Equal(t, http.StatusNotFound, api(t, http.MethodPost, screenPath(plain, "/browser/takeover"), nil).status, "SCREEN-1: a Bot with no target on")

	bot := screenBot(t)
	other := api(t, http.MethodPost, screenPath(bot, "/phone/takeover"), nil)
	assert.Equal(t, http.StatusNotFound, other.status, other.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, other.code, "SCREEN-1: a target the Bot declares none of")

	notHeld := api(t, http.MethodPost, screenPath(bot, "/browser/handback"), nil)
	assert.Equal(t, http.StatusConflict, notHeld.status, notHeld.raw)
	assert.Equal(t, v1alpha1.ErrScreenNotHeld, notHeld.code, "SCREEN-4")
	input := api(t, http.MethodPost, screenPath(bot, "/browser/input"), []byte(`{"type":"click","x":1,"y":1}`))
	assert.Equal(t, http.StatusConflict, input.status, input.raw)
	assert.Equal(t, v1alpha1.ErrScreenNotHeld, input.code, "SCREEN-5: no input while the Bot has it")

	require.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/takeover"), nil).status)
	again := api(t, http.MethodPost, screenPath(bot, "/browser/takeover"), nil)
	assert.Equal(t, http.StatusConflict, again.status, again.raw)
	assert.Equal(t, v1alpha1.ErrScreenHeld, again.code, "SCREEN-4")
	for name, body := range map[string]string{
		"an unknown type":      `{"type":"drag"}`,
		"no type":              `{}`,
		"a body not JSON":      `not json`,
		"the Bot's tool shape": `{"type":"screen_click"}`,
	} {
		got := api(t, http.MethodPost, screenPath(bot, "/browser/input"), []byte(body))
		assert.Equal(t, http.StatusBadRequest, got.status, "SCREEN-5: %s: %s", name, got.raw)
		assert.Equal(t, v1alpha1.ErrInvalidRequest, got.code, "SCREEN-5: %s", name)
	}
	// Control: a click is taken while held.
	assert.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/input"), []byte(`{"type":"click","x":1,"y":1}`)).status)
	assert.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/input"), []byte(`{"type":"text","text":"hi"}`)).status)
	assert.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/input"), []byte(`{"type":"scroll","dy":10}`)).status)
	require.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/handback"), nil).status)
}

// screenTakeOverAndHandBack holds SCREEN-4: a take over shows as held, and a hand back ends it.
func screenTakeOverAndHandBack(t *testing.T) {
	bot := screenBot(t)
	held := func() bool {
		got := api(t, http.MethodGet, screenPath(bot, ""), nil)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		var list v1alpha1.ScreenTargets
		got.unmarshal(t, &list)
		require.Len(t, list.Targets, 1)
		return list.Targets[0].Held
	}
	assert.False(t, held())
	require.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/takeover"), nil).status)
	assert.True(t, held(), "SCREEN-4: held after a take over")
	require.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/handback"), nil).status)
	assert.False(t, held(), "SCREEN-4: the Bot's again after a hand back")
}

// screenStreamsFrames holds SCREEN-3: the stream carries a PNG frame as an event once a browser runs.
func screenStreamsFrames(t *testing.T) {
	bot := screenBot(t)
	require.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/takeover"), nil).status)
	defer api(t, http.MethodPost, screenPath(bot, "/browser/handback"), nil)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost"+v1alpha1.Prefix+screenPath(bot, "/browser/frames"), nil)
	require.NoError(t, err)
	response, err := clientOf(socket).Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.True(t, strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream"), "SCREEN-3")
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var frame v1alpha1.ScreenFrame
		require.NoError(t, json.Unmarshal([]byte(data), &frame))
		png, err := base64.StdEncoding.DecodeString(frame.PNG)
		require.NoError(t, err)
		assert.Equal(t, "\x89PNG", string(png[:4]), "SCREEN-3: a frame is a PNG")
		return
	}
	t.Fatalf("SCREEN-3: the stream ended with no frame: %v", lines.Err())
}

// screenClearsAProfileOfABotWithNoTask holds SCREEN-7: a Bot that holds a task is 409 bot_busy, and the
// same call is 204 once the task ends.
func screenClearsAProfileOfABotWithNoTask(t *testing.T) {
	bot := screenBot(t)
	run(t, "task", "start", bot, "Browses")
	busy := api(t, http.MethodPost, screenPath(bot, "/browser/clear-profile"), nil)
	assert.Equal(t, http.StatusConflict, busy.status, busy.raw)
	assert.Equal(t, v1alpha1.ErrBotBusy, busy.code, "SCREEN-7")
	run(t, "task", "end", bot, v1alpha1.OutcomeDone)
	assert.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/browser/clear-profile"), nil).status, "SCREEN-7: a Bot with no task")
}

// screenConfirmsATaskOfABotWithATarget holds SCREEN-10: the owner's confirmation is 204 for a Bot that declares a
// target on, and 404 for a Bot that declares none and for one the place does not hold.
func screenConfirmsATaskOfABotWithATarget(t *testing.T) {
	bot := screenBot(t)
	assert.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(bot, "/confirm-task"), nil).status, "SCREEN-10")

	plain := unique("plain")
	putBot(t, plain, "")
	none := api(t, http.MethodPost, screenPath(plain, "/confirm-task"), nil)
	assert.Equal(t, http.StatusNotFound, none.status, none.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, none.code, "SCREEN-10: a Bot with no target")
	missing := api(t, http.MethodPost, screenPath(unique("missing"), "/confirm-task"), nil)
	assert.Equal(t, http.StatusNotFound, missing.status, missing.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, missing.code, "SCREEN-10: a Bot the place does not hold")
}

// screenRefusesAForbiddenTarget holds SCREEN-11: a target the place's decision forbids lists as stopped, its take over,
// input, stream and clearing are 409 screen_stopped, and its hand back, which holds nothing of it, is as for any.
func screenRefusesAForbiddenTarget(t *testing.T) {
	bot := forbiddenScreenBot(t)
	list := api(t, http.MethodGet, screenPath(bot, ""), nil)
	require.Equal(t, http.StatusOK, list.status, list.raw)
	var targets v1alpha1.ScreenTargets
	list.unmarshal(t, &targets)
	require.Len(t, targets.Targets, 1)
	assert.Equal(t, v1alpha1.ScreenStopped, targets.Targets[0].State, "SCREEN-11")
	for _, route := range []struct{ method, path, body string }{
		{http.MethodPost, "/browser/takeover", ""},
		{http.MethodPost, "/browser/input", `{"type":"click","x":1,"y":1}`},
		{http.MethodGet, "/browser/frames", ""},
		{http.MethodPost, "/browser/clear-profile", ""},
	} {
		got := api(t, route.method, screenPath(bot, route.path), []byte(route.body))
		assert.Equal(t, http.StatusConflict, got.status, "SCREEN-11: %s: %s", route.path, got.raw)
		assert.Equal(t, v1alpha1.ErrScreenStopped, got.code, "SCREEN-11: %s", route.path)
	}
	// Control: the same calls of a Bot the decision does not name are served.
	allowed := screenBot(t)
	assert.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(allowed, "/browser/takeover"), nil).status)
	assert.Equal(t, http.StatusNoContent, api(t, http.MethodPost, screenPath(allowed, "/browser/handback"), nil).status)
}
