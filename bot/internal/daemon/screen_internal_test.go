package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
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
}

func (f *screenTarget) Tabs(context.Context) ([]screen.Tab, error) { return []screen.Tab{}, nil }
func (f *screenTarget) Open(_ context.Context, url string) (screen.Tab, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, url)
	return screen.Tab{ID: "t1", URL: url}, nil
}
func (f *screenTarget) Navigate(context.Context, string, string) error { return nil }
func (f *screenTarget) Read(context.Context, string) (screen.Reading, error) {
	return screen.Reading{Host: "allowed.test"}, nil
}
func (f *screenTarget) Screenshot(context.Context, string) ([]byte, error) { return nil, nil }
func (f *screenTarget) Click(context.Context, string, int64) error         { return nil }
func (f *screenTarget) ClickAt(context.Context, string, float64, float64) (int64, error) {
	return 0, nil
}
func (f *screenTarget) Type(context.Context, string, int64, string) error      { return nil }
func (f *screenTarget) Scroll(context.Context, string, float64, float64) error { return nil }
func (f *screenTarget) Close() error                                           { f.closed.Store(true); return nil }

type screenLauncher struct {
	target *screenTarget
	hosts  atomic.Value // []string of the last start
}

func (l *screenLauncher) Launch(_ context.Context, _ string, hosts []string) (screen.Target, error) {
	l.hosts.Store(hosts)
	return l.target, nil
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
	s.tools.screens, s.tools.round = launcher, 20*time.Millisecond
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
	s.tools.screens = &screenLauncher{target: &screenTarget{}}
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
	s.tools.screens = launcher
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
	s.tools.screens, s.tools.round = launcher, 20*time.Millisecond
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
	s.tools.screens = &screenLauncher{target: &screenTarget{}}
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
	s.tools.screens = &screenLauncher{target: &screenTarget{}}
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
	s.tools.log = slog.New(slog.NewTextHandler(&logs, nil))
	s.tools.screens = &screenLauncher{target: &screenTarget{}}
	socket := screenSocketOf(t, s, place, provider)
	taskInHand(t, svc, "task-1")
	_, err := s.ConfirmScreenTask("ada")
	require.NoError(t, err)
	_, _ = screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})

	_, _ = screenCall(t, socket, "screen_type", map[string]any{"target": "browser", "ref": "e1", "text": "correct-horse-battery"})

	assert.Contains(t, logs.String(), "screen_type")
	assert.NotContains(t, logs.String(), "correct-horse-battery")
}
