package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/botsession"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// lastingProvider is a provider whose workspaces' tasks go on over the daemon's restart.
type lastingProvider struct {
	*workspacefake.Provider
	mu       sync.Mutex
	work     botsession.Work
	outdated bool
	narrowed [][]workspace.EgressRule
	narrows  error
	made     int
	// taskEnd is the end of a task the workspace before kept, and unreadable why it cannot be read.
	taskEnd    []agent.Event
	unreadable error
	// account is the engine account the workspace runs on.
	account string
}

func (p *lastingProvider) Get(ctx context.Context, name workspace.Name) (workspace.Workspace, error) {
	held, err := p.Provider.Get(ctx, name)
	if err == nil && p.account != "" {
		held.Spec.Labels = maps.Clone(held.Spec.Labels)
		held.Spec.Labels[hostworkspace.LabelAccount] = p.account
	}

	return held, err
}

func (p *lastingProvider) Create(ctx context.Context, name workspace.Name, spec workspace.Spec) (workspace.Workspace, bool, error) {
	p.mu.Lock()
	p.made++
	p.mu.Unlock()

	return p.Provider.Create(ctx, name, spec)
}

func (p *lastingProvider) Replaces(ctx context.Context, name workspace.Name, spec workspace.Spec) (bool, error) {
	held, err := p.Provider.Get(ctx, name)
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.outdated || !workspace.SameSpec(held.Spec, spec), err
}

// What the access server asks of a provider by its methods is asked of the host sandbox.
var _ replacer = (*hostworkspace.Provider)(nil)

func (p *lastingProvider) Version(workspace.Name) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.outdated {
		return "before"
	}

	return "now"
}

func (p *lastingProvider) Work(context.Context, workspace.Name) botsession.Work {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.work
}

func (p *lastingProvider) Narrow(_ context.Context, _ workspace.Name, rules []workspace.EgressRule) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.narrowed = append(p.narrowed, rules)

	return p.narrows
}

func (p *lastingProvider) TaskEnd(workspace.Name) ([]agent.Event, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.taskEnd, p.unreadable
}

func (p *lastingProvider) DropTaskEnd(workspace.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.taskEnd, p.unreadable = nil, nil

	return nil
}

func (p *lastingProvider) works(work botsession.Work) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.work = work
}

// lasting is a server whose Bot "ada", which declares egress to hosts, holds a workspace of a lastingProvider.
type lasting struct {
	*testing.T
	s        *accessServer
	place    *onePlace
	svc      Service
	provider *lastingProvider
	resolve  func(string) ([]netip.Addr, error)
	now      time.Time
	acquire  func() int
}

func newLasting(t *testing.T, hosts ...string) *lasting {
	t.Helper()
	l := &lasting{T: t, resolve: resolveEgressHost, now: time.Now()}
	l.s, l.place, _, _, l.svc = placeOwnedAccessWith(t, true,
		func(host string) ([]netip.Addr, error) { return l.resolve(host) }, func() time.Time { return l.now })
	l.s.now = func() time.Time { return l.now }
	l.provider = &lastingProvider{Provider: workspacefake.New(workspace.Capabilities{Labels: true, PublicNetwork: true, Egress: true})}
	l.s.providers["container"].Provider = routed{public: l.provider, isolated: l.s.providers["container"].Isolated}
	putBotWithEgressHosts(t, l.svc, hosts...)
	key := newKey(t)
	l.acquire = func() int {
		status, _ := acquire(t, l.s, l.place, key)
		return status
	}
	require.Equal(t, http.StatusOK, l.acquire())
	l.held()

	return l
}

func (l *lasting) held() workspace.Workspace {
	l.Helper()
	all, err := l.provider.List(l.Context())
	require.NoError(l, err)
	require.Len(l, all, 1)

	return all[0]
}

// begins has the host begin the message's task, and ends has it tell the end.
func (l *lasting) begins(id string) error {
	l.Helper()
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(l.svc.(*service).opts.StateDir), "ada"))
	if err := records.Create(id, l.now); err != nil {
		require.ErrorIs(l, err, bot.ErrMessageHeld)
	}
	_, err := l.svc.MessageEnvironment("ada", id)

	return err
}

func (l *lasting) ends(id string) {
	l.Helper()
	require.NoError(l, bot.NewMessageRecords(filepath.Join(MessagesDir(l.svc.(*service).opts.StateDir), "ada")).Finish(id, agent.OutcomeCompleted, "", l.now))
}

func (l *lasting) look() {
	l.s.mu.Lock()
	due := map[workspace.Name]*move{}
	for name, m := range l.s.moves {
		due[name] = m
	}
	l.s.mu.Unlock()
	for name, m := range due {
		l.s.moveOnceIdle(l.Context(), name, m)
	}
}

func TestAccessServer_ReplacesAWorkspaceOnlyOnceItsBotsTaskEnded(t *testing.T) {
	l := newLasting(t, "example.com")
	require.NoError(t, l.begins("first"))
	l.provider.works(botsession.Working)
	before := l.held()
	l.resolve = func(string) ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("93.184.216.99")}, nil }
	delete(l.svc.(*service).egress, "ada") // as after the daemon's restart

	require.Equal(t, http.StatusOK, l.acquire())
	assert.Equal(t, before.Spec, l.held().Spec, "its task runs on in the workspace it began in")
	assert.Equal(t, 1, l.provider.made)
	assert.Empty(t, l.provider.narrowed, "every host it reaches is declared still")
	require.Error(t, l.begins("second"), "no other task begins there")
	require.NoError(t, l.begins("first"), "the one in hand goes on")
	l.look()
	assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase)

	l.provider.works(botsession.Idle)
	l.look()
	assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase, "its end is not read yet")

	l.ends("first")
	l.look()
	assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase)
	require.NoError(t, l.begins("second"))
	require.Equal(t, http.StatusOK, l.acquire())
	assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase)
	assert.Equal(t, "93.184.216.99/32", l.held().Spec.Egress[0].Prefix.String())
}

func TestAccessServer_ReplacesAnIdleWorkspaceAtOnce(t *testing.T) {
	for name, work := range map[string]botsession.Work{"no session": botsession.None, "an idle one": botsession.Idle} {
		t.Run(name, func(t *testing.T) {
			l := newLasting(t, "example.com")
			l.provider.works(work)
			putBotWithEgressHosts(t, l.svc, "other.example")
			require.Equal(t, http.StatusOK, l.acquire())
			assert.Equal(t, "93.184.216.35/32", l.held().Spec.Egress[0].Prefix.String())
			assert.Empty(t, l.s.moves)
			require.NoError(t, l.begins("first"))
		})
	}
}

func TestAccessServer_AWorkspaceOfAnotherVersionMovesOnceItsTaskEnded(t *testing.T) {
	l := newLasting(t, "example.com")
	l.provider.outdated = true
	l.provider.works(botsession.Working)
	require.Equal(t, http.StatusOK, l.acquire())
	assert.Equal(t, 1, l.provider.made)
	assert.Equal(t, "before", l.place.put.Version, "WS-3")
	l.provider.works(botsession.Idle)
	l.look()
	assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase)
}

func TestAccessServer_AWorkspaceOfTheVersionBeforeMovesUnasked(t *testing.T) {
	l := newLasting(t, "example.com")
	l.s.keeps, l.s.own = l.svc.KeepsWorkspace, l.svc
	l.provider.works(botsession.Working)
	l.s.stopStrays(t.Context(), true)
	assert.Empty(t, l.s.moves, "it is of the daemon's own version")

	l.provider.outdated = true // as once a trial has passed
	l.s.stopStrays(t.Context(), false)
	assert.Empty(t, l.s.moves, "the bots' host is not back yet")
	l.s.stopStrays(t.Context(), true)
	l.look()
	assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase, "its task goes on")
	require.Error(t, l.begins("next"), "no other begins there")
	l.provider.works(botsession.None)
	l.look()
	assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase)
	require.NoError(t, l.begins("next"))
}

func TestAccessServer_LooksForTheVersionBeforeOnceTheHostHadTimeToComeBack(t *testing.T) {
	l := newLasting(t, "example.com")
	l.s.keeps, l.s.own = l.svc.KeepsWorkspace, l.svc
	l.provider.outdated = true
	l.provider.works(botsession.None)
	synctest.Test(t, func(t *testing.T) {
		l.s.now = time.Now
		ctx, cancel := context.WithCancel(t.Context())
		go l.s.moveIdle(ctx)
		time.Sleep(unreadWait - time.Second)
		synctest.Wait()
		assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase)
		time.Sleep(strayCheck)
		synctest.Wait()
		assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase)
		cancel()
	})
}

func TestAccessServer_AWorkspaceKeptReachesNoHostDeclaredNoMore(t *testing.T) {
	l := newLasting(t, "example.com", "other.example")
	l.provider.works(botsession.Working)
	putBotWithEgressHosts(t, l.svc, "other.example")
	require.Equal(t, http.StatusOK, l.acquire())
	assert.Equal(t, 1, l.provider.made)
	require.Len(t, l.provider.narrowed, 1)
	assert.Equal(t, []workspace.EgressRule{{Prefix: netip.MustParsePrefix("93.184.216.35/32"), Protocol: workspace.ProtocolTCP}}, l.provider.narrowed[0])

	// Where the addresses are not known, none is reached.
	putBotWithEgressHosts(t, l.svc, "unknown.example")
	require.Equal(t, http.StatusOK, l.acquire())
	require.Len(t, l.provider.narrowed, 2)
	assert.Empty(t, l.provider.narrowed[1])
	l.provider.works(botsession.None)
	l.look()
	assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase)
	assert.Equal(t, http.StatusServiceUnavailable, l.acquire())
}

func TestAccessServer_EndsAtOnceAWorkspaceThatMayNotGoOn(t *testing.T) {
	t.Run("it cannot be narrowed", func(t *testing.T) {
		l := newLasting(t, "example.com")
		l.provider.works(botsession.Working)
		l.provider.narrows = errors.New("gone")
		putBotWithEgressHosts(t, l.svc, "other.example")
		require.Equal(t, http.StatusOK, l.acquire())
		assert.Equal(t, "93.184.216.35/32", l.held().Spec.Egress[0].Prefix.String())
		assert.Empty(t, l.s.moves)
	})
	t.Run("it cannot be narrowed and nothing takes its place yet", func(t *testing.T) {
		l := newLasting(t, "example.com")
		l.provider.works(botsession.Working)
		l.provider.narrows = errors.New("gone")
		putBotWithEgressHosts(t, l.svc, "unknown.example")
		assert.Equal(t, http.StatusServiceUnavailable, l.acquire())
		assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase)
	})
}

func TestService_AStartThatCannotReadTheDeclarationsDropsNothing(t *testing.T) {
	dir := t.TempDir()
	opts := Options{StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"), BindingsDir: filepath.Join(dir, "bindings")}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	for _, name := range []string{"ada", "bob"} {
		require.NoError(t, os.WriteFile(filepath.Join(opts.DeclarationsDir, name+".json"),
			[]byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"`+name+`"},"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"}}}`), 0o600))
	}
	first, err := NewService(opts)
	require.NoError(t, err)
	ada, ok, err := first.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	_, err = first.SetStopped("bob", true)
	require.NoError(t, err)
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(opts.StateDir), "ada"))
	require.NoError(t, records.Create("m", time.Now()))
	require.NoError(t, records.Finish("m", agent.OutcomeCompleted, "said", time.Now()))

	// A file in the folder's place cannot be read as one.
	aside := opts.DeclarationsDir + ".aside"
	require.NoError(t, os.Rename(opts.DeclarationsDir, aside))
	require.NoError(t, os.WriteFile(opts.DeclarationsDir, nil, 0o600))
	blind, err := NewService(opts)
	require.NoError(t, err)
	assert.True(t, blind.KeepsWorkspace("ada", ada.UID))
	assert.False(t, blind.KeepsWorkspace("bob", "any"), "that it is stopped is kept elsewhere")
	// What is kept is written again meanwhile.
	_, _, err = blind.PutObject(v1alpha1.KindBot, "eve", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"eve"},"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"}}}`), Precondition{})
	require.NoError(t, err)
	record, err := records.Get("m")
	require.NoError(t, err)
	assert.Equal(t, "said", record.Result)

	require.NoError(t, os.Remove(opts.DeclarationsDir))
	require.NoError(t, os.Rename(aside, opts.DeclarationsDir))
	next, err := NewService(opts)
	require.NoError(t, err)
	again, ok, err := next.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, ada.UID, again.UID)
	_, ok, err = next.AccessBot("bob")
	require.NoError(t, err)
	assert.False(t, ok, "it is stopped still")
	assert.False(t, next.KeepsWorkspace("ada", "another"))
}

// stopsAfter has the Bot stop after its task in hand, which is of message.
func stopsAfter(message string) func(*lasting) {
	return func(l *lasting) {
		l.svc.SetHost(v1alpha1.HostRunning, "child-1", "")
		require.NoError(l, l.svc.ReportTask("child-1", "ada", "t-1", hosting.Task{Summary: "Message", Message: message}))
		entry, err := l.svc.StopAfterCurrent("ada")
		require.NoError(l, err)
		require.True(l, entry.Stopping)
	}
}

func TestAccessServer_StopsTheWorkspaceOfABotThePlaceHoldsNoMore(t *testing.T) {
	for name, c := range map[string]struct {
		gone  func(l *lasting)
		phase workspace.Phase
	}{
		"it is held": {gone: func(*lasting) {}, phase: workspace.PhaseRunning},
		"its declaration went": {gone: func(l *lasting) {
			require.NoError(l, l.svc.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
		}, phase: workspace.PhaseStopped},
		"it is stopped": {gone: func(l *lasting) {
			_, err := l.svc.SetStopped("ada", true)
			require.NoError(l, err)
		}, phase: workspace.PhaseStopped},
		"it was to stop after its task, of no message": {gone: stopsAfter(""), phase: workspace.PhaseStopped},
		"it is to stop after its task":                 {gone: stopsAfter("theirs"), phase: workspace.PhaseRunning},
		"another has its name": {gone: func(l *lasting) {
			require.NoError(l, l.svc.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
			putBotWithEgressHosts(l.T, l.svc, "example.com")
			bot, ok, err := l.svc.AccessBot("ada")
			require.NoError(l, err)
			require.True(l, ok)
			require.NotEqual(l, l.held().Spec.Labels[labelBotUID], bot.UID)
		}, phase: workspace.PhaseStopped},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLasting(t, "example.com")
			l.provider.works(botsession.Working)
			c.gone(l)
			// The daemon that starts next reads what the one before kept.
			next, err := NewService(l.svc.(*service).opts)
			require.NoError(t, err)
			l.s.keeps = next.KeepsWorkspace
			ctx, end := context.WithCancel(t.Context())
			ended := make(chan struct{})
			go func() { defer close(ended); l.s.moveIdle(ctx) }()
			time.Sleep(100 * time.Millisecond)
			end()
			<-ended
			assert.Equal(t, c.phase, l.held().Status.Phase)
		})
	}
}

// stalledProvider answers no List.
type stalledProvider struct{ *lastingProvider }

func (stalledProvider) List(ctx context.Context) ([]workspace.Workspace, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAccessServer_AProviderThatDoesNotAnswerHoldsUpNoLookForStrays(t *testing.T) {
	l := newLasting(t, "example.com")
	l.s.keeps, l.s.providerTimeout = l.svc.KeepsWorkspace, 50*time.Millisecond
	l.s.providers["container"].Provider = stalledProvider{l.provider}
	done := make(chan struct{})
	go func() { defer close(done); l.s.stopStrays(t.Context(), false) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it waits for the provider")
	}
}

func TestService_TaskInHandReadsTheTasksBegunAlone(t *testing.T) {
	l := newLasting(t, "example.com")
	assert.Empty(t, l.svc.TasksBegun("ada"))
	require.NoError(t, l.begins("first"))
	require.NoError(t, bot.NewMessageRecords(filepath.Join(MessagesDir(l.svc.(*service).opts.StateDir), "ada")).Create("waits", l.now))
	begun := l.svc.TasksBegun("ada")
	require.Equal(t, []string{"first"}, begun)
	assert.True(t, l.svc.TaskInHand("ada", begun))
	assert.False(t, l.svc.TaskInHand("ada", nil), "no other record is read")
	l.ends("first")
	assert.False(t, l.svc.TaskInHand("ada", begun))
	assert.False(t, l.svc.TaskInHand("ada", []string{"never held"}))
}

func TestMayGoOn(t *testing.T) {
	of := func(labels ...string) workspace.Spec {
		s := workspace.Spec{Labels: map[string]string{}}
		for i := 0; i < len(labels); i += 2 {
			s.Labels[labels[i]] = labels[i+1]
		}
		return s
	}
	confined := of(hostworkspace.LabelConfined, "true")
	assert.True(t, mayGoOn(of(), of("other", "label")))
	assert.False(t, mayGoOn(of(), confined))
	assert.True(t, mayGoOn(confined, confined))
	assert.True(t, mayGoOn(confined, of()))
	assert.False(t, mayGoOn(of(), of(labelHarness, "codex")))
}

func TestAccessServer_ATaskWhoseEndNobodyReadsKeepsNoWorkspaceForever(t *testing.T) {
	l := newLasting(t, "example.com")
	require.NoError(t, l.begins("first"))
	l.provider.outdated = true
	l.provider.works(botsession.Idle)
	require.Equal(t, http.StatusOK, l.acquire())
	l.look()
	l.now = l.now.Add(unreadWait - time.Second)
	l.look()
	assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase)
	l.now = l.now.Add(time.Second)
	l.look()
	assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase)
}

func TestAccessServer_ForgetsTheMoveOfABotThatIsGone(t *testing.T) {
	l := newLasting(t, "example.com")
	l.provider.outdated = true
	l.provider.works(botsession.Working)
	require.Equal(t, http.StatusOK, l.acquire())
	require.Len(t, l.s.moves, 1)
	require.Error(t, l.begins("next"))
	l.place.uid = "another"
	for _, m := range l.s.moves {
		m.uid = "another"
	}
	l.look()
	assert.Empty(t, l.s.moves)
	require.NoError(t, l.begins("next"))
}

// goingOn notes what a place is told of the workspaces that go on.
type goingOn struct {
	Service
	said []string
}

func (g *goingOn) WorkspaceGoesOn(name, account string, works bool) {
	g.said = append(g.said, fmt.Sprint(name, " ", account, " ", works))
}

func TestAccessServer_TellsWhatTheWorkspaceItKeepsRunsOn(t *testing.T) {
	for name, outdated := range map[string]bool{"the same": false, "one to be made anew": true} {
		t.Run(name, func(t *testing.T) {
			l := newLasting(t, "example.com")
			place := &goingOn{Service: l.svc}
			l.place.Service = place
			l.provider.account, l.provider.outdated = "first", outdated
			l.provider.works(botsession.Working)
			require.Equal(t, http.StatusOK, l.acquire())
			assert.Equal(t, []string{"ada first true"}, place.said)
			l.provider.works(botsession.Idle)
			require.Equal(t, http.StatusOK, l.acquire())
			if outdated {
				assert.Len(t, place.said, 1, "it was made anew")
				return
			}
			assert.Equal(t, "ada first false", place.said[1])
		})
	}
}

// hostsOwn serves the workspaces of l's place to its host child, as the daemon does, over l's provider.
func (l *lasting) hostsOwn() {
	l.Helper()
	_, err := NewAccessServer(AccessOptions{
		Places:     HostWorkspaces(l.svc),
		Workspaces: []WorkspaceProvider{{Name: "container", Provider: l.provider}},
		Origin:     "https://access.example",
	})
	require.NoError(l, err)
}

// A stopped Bot's engine works on for as long as its workspace stands, and the Bot started again would wait
// behind it, so the stop itself ends the workspace (STOP-1).
func TestAccessServer_AStopEndsTheBotsWorkspaceAtOnce(t *testing.T) {
	l := newLasting(t, "example.com")
	l.hostsOwn()
	require.NoError(t, l.begins("first"))
	l.provider.works(botsession.Working)

	_, err := l.svc.SetStopped("ada", true)
	require.NoError(t, err)

	assert.Equal(t, workspace.PhaseStopped, l.held().Status.Phase, "no look for strays ran")

	_, err = l.svc.SetStopped("ada", false)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, l.acquire())
	assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase, "a start has a workspace again")
	require.NoError(t, l.begins("second"), "and its message waits for no task of before")
}

func TestAccessServer_AStartAndAPendingStopEndNoWorkspace(t *testing.T) {
	l := newLasting(t, "example.com")
	l.hostsOwn()
	require.NoError(t, l.begins("first"))
	l.provider.works(botsession.Working)

	_, err := l.svc.StopAfterCurrent("ada")
	require.NoError(t, err)
	_, err = l.svc.SetStopped("ada", false)
	require.NoError(t, err)

	assert.Equal(t, workspace.PhaseRunning, l.held().Status.Phase)
}
