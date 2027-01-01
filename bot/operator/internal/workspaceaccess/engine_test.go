package workspaceaccess_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// bodyPlace is the place of the Bots that run on a body.
const bodyPlace = "agent-sandbox-body"

// engineCalls keeps what a change of engine was told, and answers err.
type engineCalls struct {
	// runs is the engine Engine answers.
	runs    string
	mu      sync.Mutex
	err     error
	called  []enginechange.Call
	told    []string
	settled map[string]string
	// refused is the answer to Called, and slow, where set, is run by each Settle.
	refused error
	slow    func(context.Context, enginechange.Pass)
}

func (e *engineCalls) tell(what string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.told = append(e.told, what)

	return e.err
}

func (e *engineCalls) Called(_ context.Context, call enginechange.Call) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.called = append(e.called, call)

	return e.refused
}

func (e *engineCalls) Open(_ context.Context, call enginechange.Call, way, run string) error {
	return e.tell("open " + way + " for " + run + " on " + call.Engine + " of " + call.Declared)
}

func (e *engineCalls) Ended(_ context.Context, _ enginechange.Call, way string) error {
	return e.tell("end " + way)
}

func (e *engineCalls) Loose(context.Context, enginechange.Call) error { return e.tell("loose") }

func (e *engineCalls) Settle(ctx context.Context, pass enginechange.Pass) error {
	e.mu.Lock()
	slow := e.slow
	e.mu.Unlock()
	if slow != nil {
		slow(ctx, pass)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	bot, declared, word := pass.Bot, pass.Declared, pass.Word
	if e.settled == nil {
		e.settled = map[string]string{}
	}
	e.settled[bot.UID] = declared
	if word {
		e.settled[bot.UID] += " with a word"
	}

	return nil
}

// Engine is the engine the Bot's process runs on, as the test has it.
func (e *engineCalls) Engine(context.Context, string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.runs, nil
}

func (e *engineCalls) heard() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	return append([]string(nil), e.told...)
}

// last is the last call a change of engine was told of.
func (e *engineCalls) last(t *testing.T) enginechange.Call {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	require.NotEmpty(t, e.called)

	return e.called[len(e.called)-1]
}

// withBodies is a place with bodies on, whose Bot declares harness and has a process on engine.
func withBodies(t *testing.T, harness, engine string, entries *controllers) (*process, *engineCalls, workspaceaccess.Declared) {
	t.Helper()
	calls := &engineCalls{}
	h := newHarness(t, options{engines: calls, controllers: entries})
	declared := h.bot()
	declared.Harness, declared.Tools = harness, nil
	h.declare(declared)
	p := h.instance(declared)
	p.pod.Engine = engine
	h.api.setPod(p.podName, p.pod)

	return p, calls, declared
}

// spacePath is the workspace of the Bot.
const spacePath = access.WorkspacesPath + "main"

// pluginsEvery is how often a place with bodies on is gone over.
const pluginsEvery = 20 * time.Millisecond

func served() *controllers {
	return &controllers{served: []string{taskEntry}, reserved: []string{taskEntry}}
}

func TestEngine_ServesAProcessTheEngineOfItsPodAndNotTheDeclaredOne(t *testing.T) {
	p, calls, declared := withBodies(t, harnessName, enginechange.Body, served())
	p.running()

	assert.Equal(t, placeholder, sessionTokensOf(t, p.tokens()).Model.Token, "it is at the bodies' place")
	call := calls.last(t)
	assert.Equal(t, enginechange.Body, call.Engine)
	assert.Equal(t, harnessName, call.Declared)
	assert.Equal(t, enginechange.Bot{Namespace: watched, Name: mira, UID: declared.UID}, call.Bot)
	assert.Equal(t, p.pod.UID+"/"+p.pod.Container, call.Process)

	p, calls, _ = withBodies(t, enginechange.Body, harnessName, served())
	p.running()
	assert.NotEqual(t, placeholder, sessionTokensOf(t, p.tokens()).Model.Token)
	assert.Equal(t, harnessName, calls.last(t).Engine)
}

func TestEngine_ServesAPodThatNamesNoneTheDeclaredOneUnlessThatIsTheBody(t *testing.T) {
	p, calls, _ := withBodies(t, harnessName, "", served())
	p.running()
	assert.Equal(t, harnessName, calls.last(t).Engine)

	p, calls, _ = withBodies(t, enginechange.Body, "", served())
	answer := p.acquire()
	assert.Equal(t, http.StatusServiceUnavailable, answer.status)
	assert.Equal(t, access.CodeWaitingForGateway, answer.code)
	assert.Empty(t, calls.called)
}

func TestEngine_RefusesAWayBeforeWhoseRunTheEngineChanges(t *testing.T) {
	entries := served()
	p, calls, declared := withBodies(t, enginechange.Body, harnessName, entries)
	p.running()
	calls.err = enginechange.ErrWait

	answer := p.call(http.MethodPut, waysPath+"/way-1", access.WayRequest{Run: oneRun})

	assert.Equal(t, http.StatusServiceUnavailable, answer.status)
	assert.Equal(t, access.CodeWaitingForGateway, answer.code)
	assert.NotEmpty(t, answer.header.Get("Retry-After"))
	assert.Empty(t, entries.issued, "a token of a run that has not begun")
	assert.Equal(t, []string{"open way-1 for " + oneRun + " on " + harnessName + " of " + enginechange.Body}, calls.heard())

	calls.err = nil
	sessionTokensOf(t, p.call(http.MethodPut, waysPath+"/way-1", access.WayRequest{Run: oneRun}))
	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath+"/way-1", nil).status)
	assert.Equal(t, http.StatusNoContent, p.call(http.MethodDelete, waysPath, nil).status)
	assert.Equal(t, []string{"end way-1", "end "}, calls.heard()[2:])
	assert.Equal(t, []string{declared.UID + "/way-1", declared.UID + "/*"}, entries.ended)

	calls.err = errors.New("it is not kept")
	assert.Equal(t, http.StatusServiceUnavailable, p.call(http.MethodDelete, waysPath+"/way-1", nil).status,
		"an end that is not kept is asked for again")
}

func TestEngine_NotesATokenWrittenOfNoWay(t *testing.T) {
	p, calls, _ := withBodies(t, harnessName, harnessName, served())
	p.running()

	require.Equal(t, http.StatusNoContent, p.write(access.File{Path: token, Content: []byte("a")}).status)
	assert.Empty(t, calls.heard())
	hub := access.File{Path: access.TokenDir + "tools/" + taskEntry + "/token", Content: []byte("a")}
	require.Equal(t, http.StatusNoContent, p.write(hub).status)
	assert.Equal(t, []string{"loose"}, calls.heard())
	calls.err = enginechange.ErrWait
	assert.Equal(t, access.CodeWaitingForGateway, p.write(hub).code)
}

// A process without the tools of a way would begin a run of none, which nothing tells the end of.
func TestEngine_AnswersNoWorkspaceWithoutTheToolsOfAWay(t *testing.T) {
	for state, unknown := range map[string]func(*harness, *controllers){
		// Its declaration is not read or is of another uid, or the connector's tools are not bound yet.
		"none is served": func(_ *harness, entries *controllers) { entries.served = nil },
		"the tool proxy's trust is not read": func(h *harness, _ *controllers) {
			h.issuer.toolTrust = "no certificate"
		},
	} {
		t.Run(state, func(t *testing.T) {
			entries := served()
			p, calls, _ := withBodies(t, harnessName, harnessName, entries)
			unknown(p.h, entries)

			for what, answer := range map[string]answered{
				"acquire": p.acquire(), "GET": p.call(http.MethodGet, mainPath, nil),
			} {
				assert.Equal(t, http.StatusServiceUnavailable, answer.status, what)
				assert.Equal(t, access.CodeWaitingForGateway, answer.code, what)
				assert.NotEmpty(t, answer.header.Get("Retry-After"), what)
			}
			if entries.served != nil {
				return // a way's token holds no trust, and the process has not learned of the way's tools
			}
			assert.Equal(t, access.CodeWaitingForGateway, p.tokens().code)
			assert.Equal(t, access.CodeWaitingForGateway, p.call(http.MethodPut, waysPath+"/way-1", nil).code)
			assert.Empty(t, calls.heard(), "no way opens")

			entries.served = []string{taskEntry}
			p.running()
		})
	}
}

func TestEngine_AnswersAWorkspaceWithoutTheToolsOfAWayWhereBodiesAreOff(t *testing.T) {
	entries := &controllers{}
	h := newHarness(t, options{controllers: entries})
	declared := h.bot()
	p := h.instance(declared)
	p.pod.Engine = enginechange.Body
	h.api.setPod(p.podName, p.pod)
	p.running()
	assert.NotEqual(t, placeholder, sessionTokensOf(t, p.tokens()).Model.Token, "the Pod's word of its engine is not read")

	entries.served, h.issuer.toolTrust = []string{taskEntry}, "no certificate"
	declared.Tools = nil
	h.declare(declared)
	var answer access.Workspace
	raw := p.acquire()
	require.NoError(t, json.Unmarshal([]byte(raw.raw), &answer))
	assert.Equal(t, http.StatusOK, raw.status)
	assert.Empty(t, answer.Tools, "it goes without the place's tools, as before")
}

func TestEngine_HasThePassSettleEachServedBot(t *testing.T) {
	p, calls, declared := withBodies(t, enginechange.Body, harnessName, served())
	p.running()
	settled := func() string {
		calls.mu.Lock()
		defer calls.mu.Unlock()
		return calls.settled[declared.UID]
	}
	require.Eventually(t, func() bool { return settled() == enginechange.Body }, 5*time.Second, 5*time.Millisecond)

	declared.EngineWord = true
	p.h.declare(declared)
	require.Eventually(t, func() bool { return settled() == enginechange.Body+" with a word" }, 5*time.Second, 5*time.Millisecond)
}

// bodyWords keeps the last word of each Bot's body.
type bodyWords struct {
	mu   sync.Mutex
	last map[string]*workspace.Status
}

func (w *bodyWords) WriteBody(_ context.Context, _ workspaceaccess.Bot, uid string, status *workspace.Status) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.last == nil {
		w.last = map[string]*workspace.Status{}
	}
	w.last[uid] = status

	return nil
}

func TestEngine_HasThePassSayHowTheBodyOfABotOnOneIsAndTakeItBackAfter(t *testing.T) {
	words := &bodyWords{}
	engines := &engineCalls{}
	h := newHarness(t, options{engines: engines, controllers: served(), bodies: words})
	declared := h.bot()
	declared.Harness, declared.Tools = enginechange.Body, nil
	h.declare(declared)
	p := h.instance(declared)
	p.pod.Engine = enginechange.Body
	h.api.setPod(p.podName, p.pod)
	p.running()
	said := func() (*workspace.Status, bool) {
		words.mu.Lock()
		defer words.mu.Unlock()
		status, told := words.last[declared.UID]
		return status, told
	}
	require.Eventually(t, func() bool { status, told := said(); return told && status != nil }, 5*time.Second, 5*time.Millisecond)

	// The Bot declares another engine while its process still runs in the body.
	engines.mu.Lock()
	engines.runs = enginechange.Body
	engines.mu.Unlock()
	declared.Harness = harnessName
	h.declare(declared)

	require.Never(t, func() bool { status, told := said(); return told && status == nil }, 200*time.Millisecond, 5*time.Millisecond)

	engines.mu.Lock()
	engines.runs = harnessName
	engines.mu.Unlock()

	require.Eventually(t, func() bool { status, told := said(); return told && status == nil }, 5*time.Second, 5*time.Millisecond)
}

func TestEngine_TakesNoNoteOfAWorkspaceAtAPlaceWithoutBodies(t *testing.T) {
	beside := &provider{
		Provider: workspacefake.New(workspace.Capabilities{Labels: true}), failWith: map[string]error{}, calls: map[string]int{},
	}
	calls := &engineCalls{}
	h := newHarness(t, options{engines: calls, controllers: served(), beside: beside, madeAt: otherPlace})
	p := h.instance(h.bot())
	p.running()
	sessionTokensOf(t, p.call(http.MethodPut, waysPath+"/way-1", nil))
	assert.Empty(t, calls.called)
	assert.Empty(t, calls.heard())
}

func TestNewService_RefusesBodiesWithoutTheirPlaces(t *testing.T) {
	_, err := workspaceaccess.NewService(workspaceaccess.Config{
		Keys: &apiServer{}, Pods: &apiServer{}, Bots: &namespaces{}, LiveBots: &namespaces{},
		Release: workspaceaccess.Release{Namespace: "garam-system", Name: "garam"}, DefaultResources: defaultResources,
		Places: map[string]workspaceaccess.Place{podProvider: {}}, Provider: podProvider,
		Engines: &workspaceaccess.Engines{Change: &engineCalls{}, Bodies: bodyPlace, Computers: podProvider},
	})
	require.ErrorContains(t, err, bodyPlace)
}

func TestEngine_AnswersToAskAgainWhereTheEngineOfTheProcessHasEnded(t *testing.T) {
	p, calls, _ := withBodies(t, harnessName, enginechange.Body, served())
	calls.mu.Lock()
	calls.refused = enginechange.ErrWait
	calls.mu.Unlock()
	for _, method := range []string{http.MethodPut, http.MethodGet} {
		answer := p.call(method, spacePath, nil)
		assert.Equal(t, http.StatusServiceUnavailable, answer.status)
		assert.Equal(t, access.CodeWaitingForGateway, answer.code)
	}
	all, err := p.h.provider.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all, "no workspace is made or started for it")
}

func TestEngine_RefusesABodyWhoseWorkspaceIsAtAPlaceWithoutBodies(t *testing.T) {
	unsupported := func(t *testing.T, p *process) {
		t.Helper()
		answer := p.acquire()
		assert.Equal(t, http.StatusUnprocessableEntity, answer.status)
		assert.Equal(t, access.CodeUnsupported, answer.code)
	}
	for _, engine := range []string{harnessName, enginechange.Body} {
		t.Run("a workspace that is there, on "+engine, func(t *testing.T) {
			beside := &provider{
				Provider: workspacefake.New(workspace.Capabilities{Labels: true}), failWith: map[string]error{}, calls: map[string]int{},
			}
			h := newHarness(t, options{engines: &engineCalls{}, controllers: served(), beside: beside, madeAt: otherPlace})
			declared := h.bot()
			h.instance(declared).running()

			declared.Harness = enginechange.Body
			h.declare(declared)
			p := h.instance(declared)
			p.pod.Engine = engine
			h.api.setPod(p.podName, p.pod)
			unsupported(t, p)
		})
	}
	t.Run("none yet, where new ones are made elsewhere", func(t *testing.T) {
		beside := &provider{
			Provider: workspacefake.New(workspace.Capabilities{Labels: true}), failWith: map[string]error{}, calls: map[string]int{},
		}
		h := newHarness(t, options{engines: &engineCalls{}, controllers: served(), beside: beside, madeAt: otherPlace})
		declared := h.bot()
		declared.Harness = enginechange.Body
		h.declare(declared)
		p := h.instance(declared)
		p.pod.Engine = harnessName
		h.api.setPod(p.podName, p.pod)
		unsupported(t, p)
		all, err := beside.List(t.Context())
		require.NoError(t, err)
		assert.Empty(t, all)
	})
}

func TestEngine_HasThePassTakeTheFirstWorkspaceOfABotAlone(t *testing.T) {
	p, calls, declared := withBodies(t, enginechange.Body, harnessName, served())
	p.running()
	declared.Attachments["other"], declared.First = workspaceaccess.Attachment{}, "other"
	p.h.declare(declared)
	// A pass that read the Bot before may still be on its way.
	time.Sleep(2 * pluginsEvery)
	calls.mu.Lock()
	calls.settled = nil
	calls.mu.Unlock()

	time.Sleep(10 * pluginsEvery)

	calls.mu.Lock()
	defer calls.mu.Unlock()
	assert.Empty(t, calls.settled)
}

func TestEngine_EndsTheCallsInHandAndTheDialsBeforeTheWays(t *testing.T) {
	entries := served()
	p, calls, declared := withBodies(t, enginechange.Body, harnessName, entries)
	p.running()
	status, conn := p.dial(t)
	require.Equal(t, http.StatusSwitchingProtocols, status)
	stuck := make(chan struct{})
	release := sync.OnceFunc(func() { close(stuck) })
	t.Cleanup(release)
	p.h.provider.set(func(held *provider) { held.stuckGet = stuck })
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		p.call(http.MethodGet, spacePath, nil)
	}()
	ended := func() []string {
		entries.mu.Lock()
		defer entries.mu.Unlock()
		return append([]string(nil), entries.ended...)
	}
	before := p.h.provider.gets()
	require.Eventually(t, func() bool { return p.h.provider.gets() > before }, 5*time.Second, time.Millisecond)
	passes := make(chan error)
	calls.mu.Lock()
	calls.slow = func(ctx context.Context, pass enginechange.Pass) {
		select {
		case passes <- pass.EndWays(ctx):
		case <-t.Context().Done():
		}
	}
	calls.mu.Unlock()

	require.Error(t, <-passes, "a call is in hand")
	assert.Empty(t, ended())
	p.h.provider.set(func(held *provider) { held.stuckGet = nil })
	release()
	<-answered
	require.Eventually(t, func() bool { return <-passes == nil }, 5*time.Second, time.Millisecond)
	assert.Contains(t, ended(), declared.UID+"/*")
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err := conn.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
}
