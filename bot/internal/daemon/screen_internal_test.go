package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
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

	ws := acquired(t, s, place, key)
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
