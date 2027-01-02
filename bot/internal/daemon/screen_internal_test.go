package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/pkg/screen"
)

// screenTarget is a target of canned answers that keeps what it was asked and whether it was closed.
type screenTarget struct {
	closed atomic.Bool
	mu     sync.Mutex
	opened []string
	// hang makes a navigation last until its call is cancelled, and entered says it began.
	hang    atomic.Bool
	entered chan struct{}
}

func (f *screenTarget) Tabs(context.Context) ([]screen.Tab, error) { return []screen.Tab{}, nil }
func (f *screenTarget) Open(_ context.Context, url string) (screen.Tab, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, url)
	return screen.Tab{ID: "t1", URL: url}, nil
}
func (f *screenTarget) Navigate(ctx context.Context, _, _ string) error {
	if !f.hang.Load() {
		return nil
	}
	f.entered <- struct{}{}
	<-ctx.Done()

	return ctx.Err()
}
func (f *screenTarget) Read(context.Context, string) (screen.Reading, error) {
	return screen.Reading{Host: "allowed.test"}, nil
}
func (f *screenTarget) Insert(context.Context, string, string) error       { return nil }
func (f *screenTarget) Screenshot(context.Context, string) ([]byte, error) { return nil, nil }
func (f *screenTarget) Click(context.Context, string, int64) error         { return nil }
func (f *screenTarget) ClickAt(context.Context, string, float64, float64) (int64, error) {
	return 0, nil
}
func (f *screenTarget) Type(context.Context, string, int64, string) error      { return nil }
func (f *screenTarget) Scroll(context.Context, string, float64, float64) error { return nil }
func (f *screenTarget) Close() error                                           { f.closed.Store(true); return nil }

type screenLauncher struct {
	target  *screenTarget
	cleared atomic.Value // the Bot of the last clear
	hosts   atomic.Value // []string of the last start
	bot     atomic.Value // the Bot of the last start
	fails   atomic.Bool  // whether a start fails
}

func (l *screenLauncher) Clear(_ context.Context, bot, _ string) error {
	l.cleared.Store(bot)
	return nil
}

func (l *screenLauncher) Launch(_ context.Context, bot, _ string, hosts []string) (screen.Target, error) {
	l.bot.Store(bot)
	l.hosts.Store(hosts)
	if l.fails.Load() {
		return nil, errors.New("no browser")
	}
	return l.target, nil
}

// hubOf is a hub over launcher that ends with the test.
func hubOf(t *testing.T, launcher ScreenLauncher, round time.Duration) *ScreenHub {
	t.Helper()
	hub := NewScreenHub(launcher, round)
	t.Cleanup(hub.Close)
	return hub
}

func screenBot(enabled string) string {
	return `,"screenTargets":[{"kind":"browser","hosts":[{"host":"allowed.test"}],"enabled":` + enabled + `}]`
}

// screenCall calls a tool at the screen socket and answers its text and whether it is an error.
func screenCall(t *testing.T, socket, tool string, args map[string]any) (string, bool) {
	t.Helper()
	status, result := rpc(t, socket, "any", "tools/call", map[string]any{"name": tool, "arguments": args})
	require.Equal(t, http.StatusOK, status)
	var got struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	require.NoError(t, json.Unmarshal(result, &got))
	text := ""
	if len(got.Content) > 0 {
		text = got.Content[0].Text
	}
	return text, got.IsError
}

// TestScreenSocket_ServesAnEnabledBrowserTargetAtTheBotsSocketAndClosesItWhenTheDeclarationDropsIt holds that a Bot that
// declares an enabled browser target is given the screen socket, which serves the tools with the target's hosts,
// refuses a file: address, and that the declaration turning the target off closes the running browser within a round.
func TestScreenSocket_ServesAnEnabledBrowserTargetAtTheBotsSocketAndClosesItWhenTheDeclarationDropsIt(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	launcher := &screenLauncher{target: &screenTarget{}}
	s.tools.screens = NewScreenHub(launcher, 20*time.Millisecond)
	key := newKey(t)

	s.tools.log = slog.New(slog.DiscardHandler)
	ws := acquired(t, s, place, key)
	taskInHand(t, svc, "task-1")
	confirmed, err := s.ConfirmScreenTask("ada")
	require.NoError(t, err)
	require.True(t, confirmed)
	assert.Equal(t, []access.Tool{{Name: "screen", Socket: "/run/garam-tools/screen"}}, ws.Tools)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	socket := filepath.Join(made[0].Spec.SocketDirs[0].Host, ScreenEntry)

	status, body := sessionTokens(t, s, place, key)
	require.Equal(t, http.StatusOK, status, "tokens: %s", body)
	var session access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &session))
	assert.Contains(t, session.Tools, "screen")

	text, isErr := screenCall(t, socket, "screen_targets", map[string]any{})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"target":"browser"`)
	assert.Contains(t, text, `"hosts":["allowed.test"]`)

	text, isErr = screenCall(t, socket, "screen_open", map[string]any{"url": "https://allowed.test/"})
	require.True(t, isErr, "no target named: %s", text)
	assert.Contains(t, text, "target-required")
	text, isErr = screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "file:///etc/passwd"})
	assert.True(t, isErr)
	assert.Contains(t, text, "site-refused")
	assert.Nil(t, launcher.hosts.Load(), "a refused address starts no browser")
	text, isErr = screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.False(t, isErr, text)
	assert.Equal(t, []string{"allowed.test"}, launcher.hosts.Load())
	assert.False(t, launcher.target.closed.Load())

	putAdaWith(t, svc, screenBot("false"))
	assert.Eventually(t, launcher.target.closed.Load, 5*time.Second, 10*time.Millisecond, "the round closes the browser the declaration no longer keeps on")
}

// TestScreenSocket_ServesNothingWhereNoTargetIsOnOrNoLauncherIsLinked holds that a Bot gets no screen socket from a daemon
// that links no launcher, and none while its target is off.
func TestScreenSocket_ServesNothingWhereNoTargetIsOnOrNoLauncherIsLinked(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	assert.Empty(t, acquired(t, s, place, newKey(t)).Tools, "no launcher")

	s, place, _, _ = socketAccess(t, v1alpha1.PlacePC, screenBot("false"))
	s.tools.screens = NewScreenHub(&screenLauncher{target: &screenTarget{}}, 0)
	assert.Empty(t, acquired(t, s, place, newKey(t)).Tools, "a target that is off")
}

// taskInHand puts a task of id in hand of ada, as her host reports one.
func taskInHand(t *testing.T, svc Service, id string) {
	t.Helper()
	s := svc.(*service)
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.activity["ada"]
	if !ok {
		a = &activity{ended: map[string]time.Time{}}
		s.activity["ada"] = a
	}
	a.currentID = id
}

// putAdaForbidding declares ada with an enabled browser target and the connectors her organization
// forbids her, as the annotation lists them.
func putAdaForbidding(t *testing.T, svc Service, forbidden string) {
	t.Helper()
	_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"ada","annotations":{"`+ForbidAnnotation+`":"`+forbidden+`"}},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]`+screenBot("true")+`}}`), Precondition{})
	require.NoError(t, err)
}

// screenSocketOf acquires ada's workspace and answers the path of her screen socket.
func screenSocketOf(t *testing.T, s *accessServer, place *onePlace, provider *workspacefake.Provider) string {
	t.Helper()
	acquired(t, s, place, newKey(t))
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	return filepath.Join(made[0].Spec.SocketDirs[0].Host, ScreenEntry)
}

// TestScreenSocket_ATaskTheOwnerHasNotConfirmedHasNoScreenCallAnswered holds garam ADR 0366's per-task
// confirmation: with no task, or a task not confirmed, a call is refused not-confirmed and starts no
// browser; confirming the task opens it; the next task is not confirmed by it; and a task confirmed
// ahead, as one given at the PC is, needs no further confirmation.
func TestScreenSocket_ATaskTheOwnerHasNotConfirmedHasNoScreenCallAnswered(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	launcher := &screenLauncher{target: &screenTarget{}}
	s.tools.screens = hubOf(t, launcher, time.Hour)
	socket := screenSocketOf(t, s, place, provider)
	open := map[string]any{"target": "browser", "url": "https://allowed.test/"}

	text, isErr := screenCall(t, socket, "screen_open", open)
	assert.True(t, isErr)
	assert.Contains(t, text, screen.CodeNotConfirmed, "no task in hand")

	taskInHand(t, svc, "task-1")
	text, isErr = screenCall(t, socket, "screen_open", open)
	assert.True(t, isErr)
	assert.Contains(t, text, screen.CodeNotConfirmed, "a task not confirmed")
	assert.Nil(t, launcher.hosts.Load(), "a refused call starts no browser")

	known, err := s.ConfirmScreenTask("ada")
	require.NoError(t, err)
	require.True(t, known)
	text, isErr = screenCall(t, socket, "screen_open", open)
	require.False(t, isErr, text)

	taskInHand(t, svc, "task-2")
	text, isErr = screenCall(t, socket, "screen_open", open)
	assert.True(t, isErr)
	assert.Contains(t, text, screen.CodeNotConfirmed, "the confirmation is of one task")

	taskInHand(t, svc, "")
	_, err = s.ConfirmScreenTask("ada") // given at the PC: its next task is confirmed
	require.NoError(t, err)
	taskInHand(t, svc, "task-3")
	text, isErr = screenCall(t, socket, "screen_open", open)
	assert.False(t, isErr, text)
}

// TestScreenSocket_AForbidOfTheOrganizationStopsTheCallsAndClosesTheBrowserWithinARound holds that the
// organization's decision is asked of the declaration at each call and each round, over a real
// connection of the socket.
func TestScreenSocket_AForbidOfTheOrganizationStopsTheCallsAndClosesTheBrowserWithinARound(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	launcher := &screenLauncher{target: &screenTarget{}}
	s.tools.screens = hubOf(t, launcher, 20*time.Millisecond)
	socket := screenSocketOf(t, s, place, provider)
	taskInHand(t, svc, "task-1")
	_, err := s.ConfirmScreenTask("ada")
	require.NoError(t, err)
	open := map[string]any{"target": "browser", "url": "https://allowed.test/"}
	text, isErr := screenCall(t, socket, "screen_open", open)
	require.False(t, isErr, text)

	putAdaForbidding(t, svc, "other, "+ScreenConnector)

	assert.Eventually(t, launcher.target.closed.Load, 5*time.Second, 10*time.Millisecond, "the round closes the forbidden browser")
	text, isErr = screenCall(t, socket, "screen_open", open)
	assert.True(t, isErr)
	assert.Contains(t, text, screen.CodeStopped)
}

// TestScreenSocket_AForbidOfAnotherConnectorStopsNothing holds that a forbid names a connector, and the
// screen's is not another's.
func TestScreenSocket_AForbidOfAnotherConnectorStopsNothing(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	s.tools.screens = hubOf(t, &screenLauncher{target: &screenTarget{}}, time.Hour)
	socket := screenSocketOf(t, s, place, provider)
	taskInHand(t, svc, "task-1")
	_, err := s.ConfirmScreenTask("ada")
	require.NoError(t, err)
	putAdaForbidding(t, svc, "mail")

	text, isErr := screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})

	assert.False(t, isErr, text)
}

// TestScreenSocket_IsTheDaemonsAloneAndRefusesAnAccountItDoesNotListOverARealConnection holds the
// socket's mode and its peer check.
func TestScreenSocket_IsTheDaemonsAloneAndRefusesAnAccountItDoesNotListOverARealConnection(t *testing.T) {
	s, place, provider, _ := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	s.tools.screens = hubOf(t, &screenLauncher{target: &screenTarget{}}, time.Hour)
	socket := screenSocketOf(t, s, place, provider)
	info, err := os.Stat(socket)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.Equal(t, os.FileMode(0o666), screenMode([]int{4242}), "named accounts connect, and the peer's uid admits them")

	other := filepath.Join(filepath.Dir(socket), "other")
	server, err := listenOn(other, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("served")) }),
		0o666, []int{os.Geteuid() + 1})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Close() })
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", other)
	}}}
	response, err := client.Get("http://garam/")
	require.NoError(t, err)
	defer response.Body.Close()
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "an account the socket does not list")

	admitted := filepath.Join(filepath.Dir(socket), "admitted")
	server2, err := listenOn(admitted, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("served")) }),
		0o666, []int{os.Geteuid()})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server2.Close() })
	client2 := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", admitted)
	}}}
	ok, err := client2.Get("http://garam/")
	require.NoError(t, err)
	defer ok.Body.Close()
	assert.Equal(t, http.StatusOK, ok.StatusCode)
}

// TestScreenSocket_TheDaemonsLogHoldsTheCallAndNotTheTextTyped holds that what a Bot types at the screen
// does not reach the daemon's log.
func TestScreenSocket_TheDaemonsLogHoldsTheCallAndNotTheTextTyped(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	var logs bytes.Buffer
	hub := hubOf(t, &screenLauncher{target: &screenTarget{}}, time.Hour)
	hub.log = slog.New(slog.NewTextHandler(&logs, nil))
	s.tools.screens = hub
	socket := screenSocketOf(t, s, place, provider)
	taskInHand(t, svc, "task-1")
	_, err := s.ConfirmScreenTask("ada")
	require.NoError(t, err)
	_, _ = screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})

	_, _ = screenCall(t, socket, "screen_type", map[string]any{"target": "browser", "ref": "e1", "text": "correct-horse-battery"})

	assert.Contains(t, logs.String(), "screen_type")
	assert.NotContains(t, logs.String(), "correct-horse-battery")
}

// screenPeer is a request context whose connection's peer is this process, as T-4 reads one.
func screenPeer(t *testing.T) context.Context {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	require.NoError(t, err)
	var conns []net.Conn
	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), fmt.Sprintf("screen-peer-%d", i))
		conn, err := net.FileConn(file)
		require.NoError(t, err)
		require.NoError(t, file.Close())
		conns = append(conns, conn)
	}
	t.Cleanup(func() {
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return v1alpha1.ConnContext(context.Background(), conns[0])
}

func screenRoute(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(screenPeer(t), method, v1alpha1.Prefix+"/objects/Bot/ada/screen"+path, strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// TestScreenCalls_ATakeOverAnswersTheBotTakenOverUntilHandBackAndRefusesASecondAccount holds that the owner's take
// over, made through the daemon's API, is what the Bot's next call at its socket finds (SCREEN-4, SCREEN-8): the
// Bot's call answers taken-over until the hand back and works after it, input is taken while held alone, an
// account that is not the owner's is refused each route, and the profile is emptied through the launcher.
func TestScreenCalls_ATakeOverAnswersTheBotTakenOverUntilHandBackAndRefusesASecondAccount(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	launcher := &screenLauncher{target: &screenTarget{}}
	hub := hubOf(t, launcher, time.Hour)
	s.tools.screens = hub
	acquired(t, s, place, newKey(t))
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	socket := filepath.Join(made[0].Spec.SocketDirs[0].Host, ScreenEntry)
	owner := NewHandler(svc, func() []int { return []int{os.Geteuid()} }, []int{os.Geteuid()}, slog.New(slog.NewTextHandler(io.Discard, nil)), WithScreens(hub))
	other := NewHandler(svc, func() []int { return []int{os.Geteuid()} }, []int{os.Geteuid() + 1}, slog.New(slog.NewTextHandler(io.Discard, nil)), WithScreens(hub))

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodGet, "/browser/frames"}, {http.MethodPost, "/browser/takeover"},
		{http.MethodPost, "/browser/handback"}, {http.MethodPost, "/browser/input"}, {http.MethodPost, "/browser/clear-profile"},
		{http.MethodPost, "/confirm-task"},
	} {
		got := screenRoute(t, other, route.method, route.path, `{"type":"click"}`)
		assert.Equal(t, http.StatusForbidden, got.Code, "%s %s: %s", route.method, route.path, got.Body)
		assert.Contains(t, got.Body.String(), v1alpha1.ErrScreenForbidden)
	}
	put := httptest.NewRequestWithContext(screenPeer(t), http.MethodPut, v1alpha1.Prefix+"/objects/Bot/ada/messages/theirs",
		strings.NewReader(`{"content":"hello","screenConfirmed":true}`))
	refusedPut := httptest.NewRecorder()
	other.ServeHTTP(refusedPut, put)
	assert.Equal(t, http.StatusForbidden, refusedPut.Code, "MSG-19: %s", refusedPut.Body)
	assert.Contains(t, refusedPut.Body.String(), v1alpha1.ErrScreenForbidden)
	_, err = svc.Message("ada", "theirs")
	assert.Error(t, err, "the Bot is given nothing")
	assert.Nil(t, launcher.hosts.Load(), "a refused account starts no browser")
	list := screenRoute(t, owner, http.MethodGet, "", "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	assert.JSONEq(t, `{"targets":[{"target":"browser","state":"ready","held":false}]}`, list.Body.String())

	assert.Equal(t, http.StatusConflict, screenRoute(t, owner, http.MethodPost, "/browser/input", `{"type":"click","x":1,"y":1}`).Code, "no input while the Bot has it")
	taskInHand(t, svc, "task-1")
	assert.Equal(t, http.StatusNoContent, screenRoute(t, owner, http.MethodPost, "/confirm-task", "").Code, "the owner confirms the task")
	text, isErr := screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.False(t, isErr, text)

	require.Equal(t, http.StatusNoContent, screenRoute(t, owner, http.MethodPost, "/browser/takeover", "").Code)
	assert.Equal(t, http.StatusConflict, screenRoute(t, owner, http.MethodPost, "/browser/takeover", "").Code, "a second take over")
	text, isErr = screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	assert.True(t, isErr)
	assert.Contains(t, text, "taken-over", "the Bot's call while the owner holds the target")
	_, isErr = screenCall(t, socket, "screen_targets", map[string]any{})
	assert.False(t, isErr, "the Bot can still list its targets")
	for _, body := range []string{`{"type":"click","x":1,"y":1}`, `{"type":"text","text":"hi"}`, `{"type":"scroll","dy":5}`} {
		assert.Equal(t, http.StatusNoContent, screenRoute(t, owner, http.MethodPost, "/browser/input", body).Code, body)
	}
	assert.Equal(t, http.StatusBadRequest, screenRoute(t, owner, http.MethodPost, "/browser/input", `{"type":"drag"}`).Code)

	require.Equal(t, http.StatusNoContent, screenRoute(t, owner, http.MethodPost, "/browser/handback", "").Code)
	text, isErr = screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	assert.False(t, isErr, "the Bot's call after the hand back: %s", text)

	busy := screenRoute(t, owner, http.MethodPost, "/browser/clear-profile", "")
	assert.Equal(t, http.StatusConflict, busy.Code, "the Bot holds a task: %s", busy.Body)
	assert.Nil(t, launcher.cleared.Load(), "a refused clear leaves the profile")
	assert.False(t, launcher.target.closed.Load(), "and the browser")

	taskInHand(t, svc, "")
	require.Equal(t, http.StatusNoContent, screenRoute(t, owner, http.MethodPost, "/browser/clear-profile", "").Code)
	assert.Equal(t, "ada", launcher.cleared.Load(), "the profile of the Bot was emptied")
	assert.True(t, launcher.target.closed.Load(), "its browser ended with it")
}

// screenOwnerOf is a handler that serves the owner's screen calls over hub.
func screenOwnerOf(svc Service, hub *ScreenHub) http.Handler {
	return NewHandler(svc, func() []int { return []int{os.Geteuid()} }, []int{os.Geteuid()}, slog.New(slog.NewTextHandler(io.Discard, nil)), WithScreens(hub))
}

// TestScreenCalls_ATakeOverEndsTheBotsCallInHandOverARealConnection holds that the owner's take over, through the
// daemon's API, does not wait for the page the Bot's call is on: the call ends at once with taken-over.
func TestScreenCalls_ATakeOverEndsTheBotsCallInHandOverARealConnection(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	target := &screenTarget{entered: make(chan struct{}, 1)}
	hub := hubOf(t, &screenLauncher{target: target}, time.Hour)
	s.tools.screens = hub
	socket := screenSocketOf(t, s, place, provider)
	owner := screenOwnerOf(svc, hub)
	taskInHand(t, svc, "task-1")
	require.Equal(t, http.StatusNoContent, screenRoute(t, owner, http.MethodPost, "/confirm-task", "").Code)
	text, isErr := screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.False(t, isErr, text)
	target.hang.Store(true)
	answered := make(chan string, 1)
	go func() {
		got, _ := screenCall(t, socket, "browser_navigate", map[string]any{"target": "browser", "url": "https://allowed.test/slow"})
		answered <- got
	}()
	select {
	case <-target.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the Bot's navigation did not begin")
	}

	taken := make(chan int, 1)
	go func() { taken <- screenRoute(t, owner, http.MethodPost, "/browser/takeover", "").Code }()
	select {
	case code := <-taken:
		assert.Equal(t, http.StatusNoContent, code)
	case <-time.After(10 * time.Second):
		t.Fatal("the take over waited for the Bot's call")
	}
	select {
	case got := <-answered:
		assert.Contains(t, got, screen.CodeTakenOver)
	case <-time.After(10 * time.Second):
		t.Fatal("the Bot's call was not ended")
	}
}

// TestScreenCalls_AForbiddenTargetIsStoppedForTheOwnerToo holds that the organization's forbid, read from the
// declaration, refuses the owner's take over, input and stream as it refuses the Bot's calls, and starts no
// browser.
func TestScreenCalls_AForbiddenTargetIsStoppedForTheOwnerToo(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	launcher := &screenLauncher{target: &screenTarget{}}
	hub := hubOf(t, launcher, time.Hour)
	s.tools.screens = hub
	acquired(t, s, place, newKey(t))
	_, err := provider.List(t.Context())
	require.NoError(t, err)
	owner := screenOwnerOf(svc, hub)
	list := screenRoute(t, owner, http.MethodGet, "", "")
	require.JSONEq(t, `{"targets":[{"target":"browser","state":"ready","held":false}]}`, list.Body.String(), "control: before the forbid")

	putAdaForbidding(t, svc, ScreenConnector)

	list = screenRoute(t, owner, http.MethodGet, "", "")
	assert.JSONEq(t, `{"targets":[{"target":"browser","state":"stopped","held":false}]}`, list.Body.String())
	for _, route := range []struct{ method, path, body string }{
		{http.MethodPost, "/browser/takeover", ""},
		{http.MethodPost, "/browser/input", `{"type":"click","x":1,"y":1}`},
		{http.MethodGet, "/browser/frames", ""},
		{http.MethodPost, "/browser/clear-profile", ""},
	} {
		got := screenRoute(t, owner, route.method, route.path, route.body)
		assert.Equal(t, http.StatusConflict, got.Code, "%s %s: %s", route.method, route.path, got.Body)
		assert.Contains(t, got.Body.String(), v1alpha1.ErrScreenStopped, route.path)
	}
	assert.Nil(t, launcher.hosts.Load(), "a refused take over starts no browser")
	assert.Nil(t, launcher.cleared.Load())
}

// TestScreenCalls_TheConfirmationIsOfABotThatDeclaresATarget holds that the owner confirms a task of a Bot that
// declares a screen target and of no other.
func TestScreenCalls_TheConfirmationIsOfABotThatDeclaresATarget(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, ``)
	hub := hubOf(t, &screenLauncher{target: &screenTarget{}}, time.Hour)
	s.tools.screens = hub
	acquired(t, s, place, newKey(t))
	_, err := provider.List(t.Context())
	require.NoError(t, err)
	owner := screenOwnerOf(svc, hub)

	got := screenRoute(t, owner, http.MethodPost, "/confirm-task", "")
	assert.Equal(t, http.StatusNotFound, got.Code, got.Body.String())
	r := httptest.NewRequestWithContext(screenPeer(t), http.MethodPost, v1alpha1.Prefix+"/objects/Bot/nobody/screen/confirm-task", nil)
	w := httptest.NewRecorder()
	owner.ServeHTTP(w, r)
	assert.Equal(t, http.StatusNotFound, w.Code, "a Bot the place does not hold")
}

// A socket removed as soon as it is made is gone when remove returns. One
// processor keeps the serving goroutine from running first by chance.
func TestListenOn_RemovingAtOnceRemovesTheSocket(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	// A Unix socket's path is short, too short for t.TempDir on some hosts.
	dir, err := os.MkdirTemp("", "listen")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "s")

	for range 20 {
		server, err := listenOn(socket, http.NotFoundHandler(), 0o600, nil)
		require.NoError(t, err)
		require.NoError(t, server.remove())
		require.NoFileExists(t, socket)
	}
}

// A confirmation made ahead (SCREEN-10) is of the next task alone, also where that task's message confirms it too.
func TestScreenSocket_AConfirmationMadeAheadIsTakenByATaskItsMessageConfirms(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	s.tools.screens = hubOf(t, &screenLauncher{target: &screenTarget{}}, time.Hour)
	socket := screenSocketOf(t, s, place, provider)
	owner := NewHandler(svc, func() []int { return []int{os.Geteuid()} }, []int{os.Geteuid()},
		slog.New(slog.NewTextHandler(io.Discard, nil)), WithScreens(s.tools.screens))
	got := screenRoute(t, owner, http.MethodPost, "/confirm-task", "")
	require.Equal(t, http.StatusNoContent, got.Code, got.Body.String())
	_, err := svc.GiveMessage("ada", "asked", v1alpha1.NewMessage{Content: "hello", ScreenConfirmed: true})
	require.NoError(t, err)
	open := map[string]any{"target": "browser", "url": "https://allowed.test/"}

	messageInHand(t, svc, "asked")
	text, isErr := screenCall(t, socket, "screen_open", open)
	assert.False(t, isErr, text)

	messageInHand(t, svc, "never-given")
	text, isErr = screenCall(t, socket, "screen_open", open)
	assert.True(t, isErr)
	assert.Contains(t, text, screen.CodeNotConfirmed)
}
