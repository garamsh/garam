package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/screen"
)

// hubSocket is a daemon with ada's hub at its socket, whose one tool is echo, and the token of ada's calls.
func hubSocket(t *testing.T) (s *accessServer, svc Service, socket, token string) {
	t.Helper()
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, hubBot)
	_, err := svc.PutToolList("ada", "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}}})
	require.NoError(t, err)
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	key := newKey(t)
	acquired(t, s, place, key)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	_, body := sessionTokens(t, s, place, key)
	var session access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &session))

	return s, svc, filepath.Join(made[0].Spec.SocketDirs[0].Host, "hub"), session.Tools["hub"].Token
}

func echo(t *testing.T, socket, token string) <-chan string {
	t.Helper()
	answers := make(chan string, 1)
	go func() {
		_, result := rpc(t, socket, token, "tools/call", map[string]any{"name": "echo", "arguments": map[string]any{}})
		answers <- string(result)
	}()

	return answers
}

func reportTask(t *testing.T, svc Service) {
	t.Helper()
	require.NoError(t, svc.ReportTask("child-1", "ada", "t-1", hosting.Task{Summary: "Uses a tool", Message: "m-1"}))
}

func TestToolSockets_StayForTheNextDaemonAndTakeNoNewCall(t *testing.T) {
	s, svc, socket, token := hubSocket(t)
	reportTask(t, svc)
	inHand := echo(t, socket, token)
	taken := svc.TakeToolCalls(t.Context(), 10*time.Second)
	require.Len(t, taken, 1)

	finished := make(chan struct{})
	go func() {
		s.FinishToolCalls(t.Context())
		close(finished)
	}()
	dead := func() bool {
		client := http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}}}
		response, err := client.Get("http://garam/")
		if err == nil {
			_ = response.Body.Close()
		}
		return err != nil
	}
	require.Eventually(t, dead, 5*time.Second, time.Millisecond, "it takes no new call")
	assert.FileExists(t, socket)
	select {
	case <-finished:
		t.Fatal("a call is in hand")
	default:
	}
	require.NoError(t, svc.AnswerToolCall(taken[0].ID, v1alpha1.ToolAnswer{Content: []json.RawMessage{json.RawMessage(`{"type":"text","text":"done"}`)}}))
	assert.Contains(t, <-inHand, "done")
	<-finished
	s.tools.closeAll()
	assert.FileExists(t, socket, "a call waits at it")

	limit, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	s.FinishToolCalls(limit) // with none left
}

func TestToolSockets_ANewSocketTakesThePlaceOfAnEarlierDaemonsAtOnce(t *testing.T) {
	s, place, provider, _ := socketAccess(t, v1alpha1.PlacePC, hubBot)
	key := newKey(t)
	acquired(t, s, place, key)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	dir := made[0].Spec.SocketDirs[0].Host
	s.tools.closeAll()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "mail"), nil, 0o600)) // of an entry declared before

	missing := atomic.Bool{}
	ctx, stop := context.WithCancel(t.Context())
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for ctx.Err() == nil {
			if _, err := os.Lstat(filepath.Join(dir, "hub")); errors.Is(err, os.ErrNotExist) {
				missing.Store(true)
			}
		}
	}()
	for range 15 { // within the Bot's limit
		acquired(t, s, place, key)
		s.tools.closeAll()
	}
	stop()
	<-watched
	assert.False(t, missing.Load(), "a call then would say that the Bot has the tool no more")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "hub", entries[0].Name())
}

func TestToolSockets_ACallWaitsForTheTaskThatRunsOnToBeReported(t *testing.T) {
	_, svc, socket, token := hubSocket(t)
	svc.WorkspaceGoesOn("ada", "", true)
	answers := echo(t, socket, token)
	assert.Empty(t, svc.TakeToolCalls(t.Context(), 100*time.Millisecond))
	assert.Empty(t, answers)
	reportTask(t, svc)
	taken := svc.TakeToolCalls(t.Context(), 10*time.Second)
	require.Len(t, taken, 1)
	assert.Equal(t, "m-1", taken[0].Task)
	require.NoError(t, svc.AnswerToolCall(taken[0].ID, v1alpha1.ToolAnswer{Content: []json.RawMessage{}}))
	<-answers
}

func TestReturnToolCalls_AreTheNextPolls(t *testing.T) {
	_, svc, socket, token := hubSocket(t)
	reportTask(t, svc)
	answers := echo(t, socket, token)
	taken := svc.TakeToolCalls(t.Context(), 10*time.Second)
	require.Len(t, taken, 1)
	svc.ReturnToolCalls(append(taken, v1alpha1.ToolCall{ID: "of none"}))
	assert.Equal(t, taken, svc.TakeToolCalls(t.Context(), 10*time.Second))
	require.NoError(t, svc.AnswerToolCall(taken[0].ID, v1alpha1.ToolAnswer{Content: []json.RawMessage{}}))
	<-answers
	svc.ReturnToolCalls(taken)
	assert.Empty(t, svc.TakeToolCalls(t.Context(), 0), "one that was answered")
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	assert.Nil(t, svc.TakeToolCalls(gone, time.Minute))
}

func TestToolCalls_WaitForTheClientAfterARestart(t *testing.T) {
	_, svc, _, _ := hubSocket(t)
	opts := svc.(*service).opts
	next, err := NewService(opts)
	require.NoError(t, err)
	s := next.(*service)
	assert.WithinDuration(t, time.Now().Add(v1alpha1.ToolHandoverWindow), s.tools.awaited, 5*time.Second)
	next.TakeToolCalls(t.Context(), 0)
	assert.Zero(t, s.tools.awaited, "one serves")

	polled := make(chan []v1alpha1.ToolCall, 1)
	go func() { polled <- next.TakeToolCalls(t.Context(), time.Minute) }()
	require.Never(t, func() bool { return len(polled) > 0 }, 100*time.Millisecond, 10*time.Millisecond)
	next.HandOverTools()
	select {
	case calls := <-polled:
		assert.Empty(t, calls)
	case <-time.After(10 * time.Second):
		t.Fatal("the poll of the client that hands over goes on")
	}
	assert.NotZero(t, s.tools.awaited, "the next client is waited for")
}

// resumingLauncher has browsers that ran on.
type resumingLauncher struct {
	screenLauncher
	running []RunningScreen
}

func (l *resumingLauncher) Running(context.Context) []RunningScreen { return l.running }

func TestScreenHub_ResumesTheBrowsersOfTheBotsThatDeclareThem(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	launcher := &resumingLauncher{}
	ran, ended := &screenTarget{}, map[string]*atomic.Bool{}
	add := func(name, bot, uid, host string, target screen.Target, err error) {
		over := &atomic.Bool{}
		ended[name] = over
		launcher.running = append(launcher.running, RunningScreen{
			Bot: bot, UID: uid, Hosts: []string{host}, Note: json.RawMessage(`{"task":"m-1"}`), End: func() { over.Store(true) },
			Take: func(context.Context) (screen.Target, error) { return target, err },
		})
	}
	add("adas", "ada", place.uid, "allowed.test", ran, nil)
	add("another host's", "ada", place.uid, "other.test", nil, nil)
	add("of one before ada", "ada", "earlier", "allowed.test", nil, nil)
	add("of nobody", "eve", "eve", "allowed.test", nil, nil)
	hub := hubOf(t, launcher, time.Hour)
	var done atomic.Int32
	hub.Resume(t.Context(), svc, func() { done.Add(1) })
	assert.EqualValues(t, 4, done.Load())
	for name, over := range ended {
		assert.Equal(t, name != "adas", over.Load(), name)
	}

	s.tools.screens = hub
	socket := screenSocketOf(t, s, place, provider)
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	reportTask(t, svc)
	text, isErr := screenCall(t, socket, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.False(t, isErr, "the task was confirmed before: %s", text)
	assert.Equal(t, []string{"https://allowed.test/"}, ran.opened)
	assert.Nil(t, launcher.hosts.Load(), "no other browser is started")
}

func TestAccessBot_RestsOnceItsHostRunsItWithNoTask(t *testing.T) {
	_, _, _, svc := socketAccess(t, v1alpha1.PlacePC, hubBot)
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	rests := func() bool {
		bot, ok, err := svc.AccessBot("ada")
		require.NoError(t, err)
		require.True(t, ok)
		return bot.Resting
	}
	assert.False(t, rests(), "its host has said nothing")
	require.NoError(t, svc.ReportAvailability("child-1", "ada", hosting.Report{Available: true}))
	assert.True(t, rests())
	svc.WorkspaceGoesOn("ada", "", true)
	assert.False(t, rests(), "its workspace runs a task that is not reported")
	reportTask(t, svc)
	assert.False(t, rests())
}
