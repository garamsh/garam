package bot_test

import (
	"bytes"
	"cmp"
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
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// The driver is checked against agentfake, interface 2's reference adapter, served behind a place
// that stands in for the workspace: its dial reaches the adapter, and its adapter token is the one
// agentfake takes.

const adapterToken = "adapter-token-0123456789abcdef0123456789"

// adapterPlace serves agentfake and dials it, counting the dials.
type adapterPlace struct {
	services []v1alpha1.ServicePermission
	// serves are the services the adapter's info answers, where release stands in for it.
	serves []string
	t      *testing.T
	server *httptest.Server
	dials  atomic.Int32
	// redialled counts the dials the place was told were answered after a break or a dial that failed.
	redialled atomic.Int32
	// tokens is whether the adapter's token is written, and ready whether the session's are.
	tokens, ready atomic.Bool
	refuse        atomic.Bool
	// answered counts the dials answered, as a 101 answers one.
	answered atomic.Int32
	// noHTTP makes each dial answer bytes that are no HTTP, and hold the connection open.
	noHTTP atomic.Bool
	// refuseInfo makes the adapter refuse info with a message carrying refusalMarker.
	refuseInfo atomic.Bool
	// release, where set, is the specRelease the adapter's info answers in place of agentfake's.
	release atomic.Pointer[string]
	// harness is what the info names where release stands in for it, agentfake's where empty.
	harness string
	// cutForget has the connection of a forget cut with no answer.
	cutForget atomic.Bool
	// holding is the number of events reads the adapter holds open, held how many it has held, and
	// broken how many it had held at the test's last break.
	holding, held atomic.Int32
	broken        int32
	// open is the number of connections dialled and not closed, and mostOpen the most at once.
	open, mostOpen atomic.Int32
	space          access.Workspace
	// moved, where set, is what the place answers in place of space.
	moved atomic.Pointer[access.Workspace]

	// ending has the session read `ending`, and sawEnding counts the reads.
	ending atomic.Bool
	// blind has the adapter say that it cannot tell what is left of a run.
	blind     atomic.Bool
	sawEnding atomic.Int32

	mu sync.Mutex
	// adapter serves interface 2, and token is the one it takes; written and writing are what the place
	// answers AdapterTokens, and next the token a Rewrite writes.
	adapter                 http.Handler
	token, written, writing string
	next                    string
	rewrites                int
	afters                  []string
	// given are the task requests the adapter was given, environment and all, in order.
	given []agent.TaskRequest
	// runs are the driver's begins and ends of runs, in order, an end once, and refuseRuns how many
	// begins to refuse first.
	runs       []string
	refuseRuns int
}

// refusalMarker is the adapter's message in a refusal, which reaches no log line and no status.
const refusalMarker = "adapter-message-marker"

func startAdapter(t *testing.T) *adapterPlace {
	t.Helper()
	p := &adapterPlace{t: t, space: access.Workspace{
		Attachment: attachment,
		Model:      access.Model{BaseURL: "https://gateway.place.test/v1"},
		Tools:      []access.Tool{{Name: tool, URL: "https://tools.place.test/" + tool}},
	}}
	p.install(adapterToken)
	p.written = adapterToken
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events") && r.URL.Query().Get("wait") != "0" {
			p.mu.Lock()
			p.afters = append(p.afters, r.URL.Query().Get("after"))
			p.mu.Unlock()
			p.held.Add(1)
			p.holding.Add(1)
			defer p.holding.Add(-1)
		}
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/tasks") {
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			var task agent.TaskRequest
			if json.Unmarshal(body, &task) == nil {
				p.mu.Lock()
				p.given = append(p.given, task)
				p.mu.Unlock()
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		if release := p.release.Load(); release != nil && strings.HasSuffix(r.URL.Path, "/info") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(agent.Info{
				Harness: cmp.Or(p.harness, agentfake.Harness), SpecRelease: *release, Services: p.serves, SeesLeft: !p.blind.Load(),
			})
			return
		}
		if p.ending.Load() && r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/sessions/bot") {
			p.sawEnding.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(agent.Session{ID: "bot", State: agent.SessionEnding})
			return
		}
		if p.cutForget.Load() && strings.HasSuffix(r.URL.Path, "/forget") {
			panic(http.ErrAbortHandler)
		}
		if p.refuseInfo.Load() && strings.HasSuffix(r.URL.Path, "/info") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"internal","message":"` + refusalMarker + `"}`))
			return
		}
		p.mu.Lock()
		adapter := p.adapter
		p.mu.Unlock()
		adapter.ServeHTTP(w, r)
	}))
	t.Cleanup(p.server.Close)
	p.tokens.Store(true)
	p.ready.Store(true)
	return p
}

// install serves a fresh agentfake, holding no session, that takes token.
func (p *adapterPlace) install(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.token = token
	p.adapter = agentfake.New(func() ([]byte, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return []byte(p.token), nil
	})
}

// restart replaces the adapter with a fresh one, as a restarted adapter container is: it holds no
// session, and takes a token the place writes on the next Rewrite. Every connection breaks.
func (p *adapterPlace) restart(token string) {
	p.install(token)
	p.mu.Lock()
	p.next = token
	p.mu.Unlock()
	p.server.CloseClientConnections()
}

func (p *adapterPlace) Dial(ctx context.Context) (net.Conn, error) {
	p.dials.Add(1)
	if p.refuse.Load() {
		return nil, errors.New("the workspace's adapter port is closed")
	}
	if p.noHTTP.Load() {
		ours, theirs := net.Pipe()
		go func() { _, _ = io.Copy(io.Discard, theirs) }()
		go func() { _, _ = theirs.Write([]byte("not an HTTP answer\r\n\r\n")) }()
		p.t.Cleanup(func() { _ = theirs.Close() })
		return ours, nil
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", p.server.Listener.Addr().String())
	if err != nil {
		return nil, err
	}
	p.answered.Add(1)
	open := p.open.Add(1)
	for most := p.mostOpen.Load(); open > most && !p.mostOpen.CompareAndSwap(most, open); most = p.mostOpen.Load() {
	}
	return &countedConn{Conn: conn, open: &p.open}, nil
}

// countedConn counts itself open until it is closed.
type countedConn struct {
	net.Conn
	open *atomic.Int32
	once sync.Once
}

func (c *countedConn) Close() error {
	c.once.Do(func() { c.open.Add(-1) })
	return c.Conn.Close()
}

func (p *adapterPlace) Redialled() { p.redialled.Add(1) }

func (p *adapterPlace) AdapterTokens() (string, string) {
	if !p.tokens.Load() {
		return "", ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.written, p.writing
}

func (p *adapterPlace) Session() (access.Workspace, bool) {
	if moved := p.moved.Load(); moved != nil {
		return *moved, p.ready.Load()
	}
	return p.space, p.ready.Load()
}

func (p *adapterPlace) Services() []v1alpha1.ServicePermission { return p.services }

// Rewrite writes the token the restarted adapter takes, as the workspace would.
func (p *adapterPlace) Rewrite() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rewrites++
	if p.next != "" {
		p.written, p.next = p.next, ""
	}
}

// BeginRun and EndRun record what the driver asked.
func (p *adapterPlace) BeginRun(_ context.Context, task, run string, ends bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.refuseRuns > 0 {
		p.refuseRuns--
		return errors.New("the place does not answer")
	}
	p.runs = append(p.runs, strings.TrimSpace(fmt.Sprintf("begin %s %t %s", task, ends, run)))
	return nil
}

func (p *adapterPlace) EndRun(context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(p.runs); n > 0 && p.runs[n-1] != "end" {
		p.runs = append(p.runs, "end")
	}
}

// RunOver answers of a run that stands on.
func (p *adapterPlace) RunOver() <-chan struct{} { return nil }

func (p *adapterPlace) ran() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.runs)
}

func (p *adapterPlace) rewritten() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.rewrites
}

// readFrom answers the cursors the driver's held events reads asked from, in order.
func (p *adapterPlace) readFrom() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.afters...)
}

// call makes one request of the adapter as the test, with the adapter's token, and answers the status
// and the body.
func (p *adapterPlace) call(method, path string, body any) (int, []byte) {
	p.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(p.t, err)
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(p.t.Context(), method, p.server.URL+agent.PathPrefix+path, reader)
	require.NoError(p.t, err)
	p.mu.Lock()
	request.Header.Set("Authorization", "Bearer "+p.token)
	p.mu.Unlock()
	response, err := p.server.Client().Do(request)
	require.NoError(p.t, err)
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	require.NoError(p.t, err)
	return response.StatusCode, data
}

// session reads the session bot, and answers false where the adapter holds none.
func (p *adapterPlace) session() (agent.Session, bool) {
	p.t.Helper()
	status, data := p.call(http.MethodGet, "sessions/bot", nil)
	if status == http.StatusNotFound {
		return agent.Session{}, false
	}
	require.Equal(p.t, http.StatusOK, status, string(data))
	var session agent.Session
	require.NoError(p.t, json.Unmarshal(data, &session))
	return session, true
}

// events reads every event of the session bot.
func (p *adapterPlace) events() []agent.Event {
	p.t.Helper()
	status, data := p.call(http.MethodGet, "sessions/bot/events?after=0&wait=0", nil)
	require.Equal(p.t, http.StatusOK, status, string(data))
	var page struct {
		Events []agent.Event `json:"events"`
	}
	require.NoError(p.t, json.Unmarshal(data, &page))
	return page.Events
}

// awaitHeldRead waits for an events read of the driver's held open, one begun since the last break.
func (p *adapterPlace) awaitHeldRead() {
	p.t.Helper()
	require.Eventually(p.t, func() bool { return p.held.Load() > p.broken && p.holding.Load() > 0 }, 5*time.Second, time.Millisecond,
		"no events read held")
}

// breakHeldRead waits for a held events read, then breaks every connection, as a restart would.
func (p *adapterPlace) breakHeldRead() {
	p.t.Helper()
	p.awaitHeldRead()
	p.broken = p.held.Load()
	p.server.CloseClientConnections()
}

// polls counts the inbox's reads that found nothing, each followed by the 10 milliseconds' wait.
func polls(waits *sleeps) int {
	var n int
	for _, d := range waits.recorded() {
		if d == 10*time.Millisecond {
			n++
		}
	}
	return n
}

func driverBot(harness string) *v1alpha1.Bot {
	return &v1alpha1.Bot{
		ObjectMeta: metav1.ObjectMeta{Name: "mira", Namespace: team},
		Spec: v1alpha1.BotSpec{
			Persona: v1alpha1.Persona{Role: "Game Lead", Instructions: "Keep the release notes short."},
			Agent:   v1alpha1.Agent{Harness: harness},
		},
	}
}

// logs is what the driver logs, kept to be read.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// runDriver runs a Driver of bot at p, its messages from the inbox directory inbox, until the test
// ends.
func runDriver(t *testing.T, p *adapterPlace, b *v1alpha1.Bot, inbox string, waits *sleeps, out *logs) *bot.Driver {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(out, nil))
	return runDriverOn(t, p, b, bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger), waits, out)
}

// runDriverOn runs a Driver of bot at p, its messages from source, until the test ends.
func runDriverOn(t *testing.T, p *adapterPlace, b *v1alpha1.Bot, source bot.MessageSource, waits *sleeps, out *logs) *bot.Driver {
	t.Helper()
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: b, Place: p, Messages: source, Sleep: waits.sleep, Logger: slog.New(slog.NewTextHandler(out, nil)),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	return driver
}

// runUntilCleanup runs driver until the test ends.
func runUntilCleanup(t *testing.T, driver *bot.Driver) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		driver.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// backoffs are the waits of a second or more: the retries', not the inbox's polls.
func backoffs(waits *sleeps) []time.Duration {
	var kept []time.Duration
	for _, d := range waits.recorded() {
		if d >= time.Second {
			kept = append(kept, d)
		}
	}
	return kept
}

func TestDriver_OpensTheSessionAndGivesEachMessageAsATaskInTurnRemovingItOnceDone(t *testing.T) {
	p := startAdapter(t)
	p.ready.Store(false)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "002-second"), "and the patch notes")
	writeFile(t, filepath.Join(inbox, "001-first"), "write the release notes")
	writeFile(t, filepath.Join(inbox, ".003-partial"), "still being written")
	writeFile(t, filepath.Join(inbox, "004 not a task id"), "skipped")
	out := &logs{}
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, out)

	// Control: no session is opened before the workspace's session tokens are written.
	require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonWaitingForWorkspace }, 5*time.Second, time.Millisecond)
	_, opened := p.session()
	assert.False(t, opened, "a session opened before the workspace's tokens are written")
	require.Eventually(t, func() bool { return slices.Contains(waits.recorded(), 500*time.Millisecond) }, 5*time.Second, time.Millisecond)
	assert.Empty(t, backoffs(waits), "a workspace not ready is looked at again after a back-off, not every half second")
	p.ready.Store(true)

	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond)
	after := polls(waits)
	require.Eventually(t, func() bool { return polls(waits) > after+1 }, 5*time.Second, time.Millisecond,
		"the inbox is not read again and found empty of tasks")
	status := driver.Status()
	assert.Equal(t, bot.SessionStatus{
		State: agent.SessionIdle, Completed: 2,
		LastTask: &bot.TaskStatus{ID: "002-second", Outcome: agent.OutcomeCompleted},
	}, status)

	session, opened := p.session()
	require.True(t, opened)
	assert.Equal(t, agent.SessionSpec{
		Bot:   agent.Bot{Name: "mira"},
		Home:  &agent.Home{Instructions: "Keep the release notes short."},
		Model: agent.Model{BaseURL: "https://gateway.place.test/v1", KeyFile: bot.ModelKeyPath},
		Tools: []agent.Tool{{Name: tool, URL: "https://tools.place.test/" + tool, TokenFile: bot.ToolTokenPath(tool)}},
	}, session.Spec)

	var order []string
	for _, event := range p.events() {
		order = append(order, event.Task+" "+string(event.Type)+" "+event.Text)
	}
	assert.Equal(t, []string{
		"001-first message write the release notes", "001-first taskDone ",
		"002-second message and the patch notes", "002-second taskDone ",
	}, order, "the messages are given by name, each after the last is done, its content the input")

	entries, err := os.ReadDir(inbox)
	require.NoError(t, err)
	var left []string
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	assert.Equal(t, []string{".003-partial", "004 not a task id"}, left, "a done task's message is removed, and no other")

	for _, secret := range []string{adapterToken, "release notes", "patch notes"} {
		assert.NotContains(t, out.String(), secret, "the log carries no token and no input or event content")
	}
	assert.Equal(t, []string{"0", "2"}, p.readFrom(), "each events read starts from the last page's next")
}

func TestDriver_ChecksTheHarnessOnceTheAdaptersTokenIsWrittenBeforeTheSessionsTokens(t *testing.T) {
	p := startAdapter(t)
	p.ready.Store(false) // the session's tokens wait, as for the place's gateway
	driver := runDriver(t, p, driverBot("claude-code"), t.TempDir(), &sleeps{}, &logs{})
	require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonHarnessMismatch }, 5*time.Second, time.Millisecond)

	// Control: the adapter of the Bot's harness waits for the session's tokens.
	q := startAdapter(t)
	q.ready.Store(false)
	other := runDriver(t, q, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, &logs{})
	require.Eventually(t, func() bool { return other.Status().Reason == bot.ReasonWaitingForWorkspace }, 5*time.Second, time.Millisecond)
	_, opened := q.session()
	assert.False(t, opened)
}

func TestDriver_OpensNoSessionOnAnAdapterOfAnotherHarness(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), "write the release notes")
	driver := runDriver(t, p, driverBot("claude-code"), inbox, &sleeps{}, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonHarnessMismatch }, 5*time.Second, time.Millisecond)
	_, opened := p.session()
	assert.False(t, opened, "a session opened on an adapter of another harness")
	assert.FileExists(t, filepath.Join(inbox, "001"), "no task is given")
	// The control is the case above: the adapter of the Bot's harness is given the session.
}

func TestDriver_DeletesASessionHeldUnderAnotherSpecAndOpensItAgain(t *testing.T) {
	p := startAdapter(t)
	earlier := agent.SessionSpec{
		Bot:   agent.Bot{Name: "mira"},
		Model: agent.Model{BaseURL: "https://gateway.place.test/old", KeyFile: bot.ModelKeyPath},
	}
	status, data := p.call(http.MethodPut, "sessions/bot", earlier)
	require.Equal(t, http.StatusCreated, status, string(data))
	status, data = p.call(http.MethodPost, "sessions/bot/tasks", agent.TaskRequest{ID: "old", Input: []agent.Input{{Text: "an earlier task"}}})
	require.Equal(t, http.StatusAccepted, status, string(data))
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), "write the release notes")
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	session, opened := p.session()
	require.True(t, opened)
	assert.Equal(t, "https://gateway.place.test/v1", session.Spec.Model.BaseURL, "the session holds the Bot's spec")
	var tasks []string
	for _, event := range p.events() {
		tasks = append(tasks, event.Task)
	}
	assert.Equal(t, []string{"001", "001"}, tasks, "the session opened again numbers its events from 1 and holds none of the earlier one's")
}

func TestDriver_DialsAgainAfterABrokenConnectionFromOneSecondDoublingTo60ResetByA101(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), agentfake.HoldText)
	writeFile(t, filepath.Join(inbox, "002"), "write the release notes")
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, &logs{})

	working := func() bool { s, ok := p.session(); return ok && s.State == agent.SessionWorking }
	require.Eventually(t, working, 5*time.Second, time.Millisecond)
	assert.Empty(t, backoffs(waits), "control: no wait before a connection breaks")
	assert.Zero(t, p.redialled.Load(), "control: the place is told of no break")

	// Two breaks of the held events read: each is dialled again after a second, the dial between
	// answered 101.
	p.breakHeldRead()
	p.breakHeldRead()
	p.awaitHeldRead()
	require.Len(t, backoffs(waits), 2)
	assert.Equal(t, int32(2), p.redialled.Load())

	// A break whose dials then fail: the waits double while they fail, and a dial answered starts
	// them again from a second.
	p.refuse.Store(true)
	p.breakHeldRead()
	require.Eventually(t, func() bool { return len(backoffs(waits)) >= 9 }, 5*time.Second, time.Millisecond)
	answered := p.answered.Load()
	p.refuse.Store(false)
	require.Eventually(t, func() bool { return p.answered.Load() > answered }, 5*time.Second, time.Millisecond)
	p.awaitHeldRead()
	assert.Equal(t, int32(3), p.redialled.Load(), "a dial that failed is told of")
	recovered := len(backoffs(waits))
	p.breakHeldRead()
	require.Eventually(t, func() bool { return len(backoffs(waits)) > recovered }, 5*time.Second, time.Millisecond)
	got := backoffs(waits)
	s := time.Second
	assert.Equal(t, []time.Duration{s, s, s, 2 * s, 4 * s, 8 * s, 16 * s, 32 * s, 60 * s}, got[:9])
	assert.Equal(t, s, got[recovered], "the wait after a 101 starts again from a second")
	assert.Equal(t, 0, driver.Status().Stopped, "control: the task has not ended")
	for _, event := range p.events() {
		assert.Equal(t, "001", event.Task, "a task given while another runs")
	}

	status, data := p.call(http.MethodPost, "sessions/bot/tasks/001/stop", nil)
	require.Equal(t, http.StatusAccepted, status, string(data))
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, 1, driver.Status().Stopped, "the events are read on to the held task's end")
	assert.NoFileExists(t, filepath.Join(inbox, "001"))
	var done []string
	for _, event := range p.events() {
		if event.Type == agent.EventTaskDone {
			done = append(done, event.Task+" "+string(event.Outcome))
		}
	}
	assert.Equal(t, []string{"001 stopped", "002 completed"}, done,
		"the task given again on each connection ran once, and the next after it")
	assert.Empty(t, driver.Status().Reason, "the session is driven again")
	assert.LessOrEqual(t, p.mostOpen.Load(), int32(2), "more connections open at once than the client's two")
}

func TestDriver_GivesADoneTaskWhoseMessageItCannotRemoveNoMore(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), "write the release notes")
	require.NoError(t, os.Chmod(inbox, 0o555))
	t.Cleanup(func() { _ = os.Chmod(inbox, 0o755) })
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	assert.FileExists(t, filepath.Join(inbox, "001"), "control: the message could not be removed")
	after := polls(waits)
	require.Eventually(t, func() bool { return polls(waits) > after+1 }, 5*time.Second, time.Millisecond,
		"the inbox is not found empty of tasks: the done task is given again")
	assert.Equal(t, agent.SessionIdle, driver.Status().State)
}

func TestDriver_OpensTheSessionAgainWhereTheAdapterLostItAndReadsItsEventsFromTheStart(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), "write the release notes")
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, &logs{})
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)

	// The adapter loses the session, as a restarted one does, and the next message finds none.
	status, data := p.call(http.MethodDelete, "sessions/bot", nil)
	require.Equal(t, http.StatusNoContent, status, string(data))
	writeFile(t, filepath.Join(inbox, "002"), "and the patch notes")

	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond,
		"the task of the session opened again is not read to its end")
	var tasks []string
	for _, event := range p.events() {
		tasks = append(tasks, event.Task)
	}
	assert.Equal(t, []string{"002", "002"}, tasks, "control: the session was opened again")
}

func TestDriver_WaitsBeforeDiallingAgainAnAdapterThatAnswersNoHTTP(t *testing.T) {
	p := startAdapter(t)
	p.noHTTP.Store(true)
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), waits, &logs{})

	require.Eventually(t, func() bool { return len(backoffs(waits)) >= 3 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, bot.ReasonAdapterUnavailable, driver.Status().Reason)
	assert.LessOrEqual(t, int(p.dials.Load()), len(backoffs(waits))+1, "a dial again with no wait before it")
	assert.Equal(t, []time.Duration{time.Second, time.Second, time.Second}, backoffs(waits)[:3],
		"each dial is answered, so each wait starts from a second")
}

// Asking the place what a task begins with begins its turn (interface 12's MSG-20), so a task still running is
// not left under another's turn.
func TestDriver_AsksNothingOfAMessageWhileTheSessionRunsAnotherTask_MSG20(t *testing.T) {
	p := startAdapter(t)
	spec := agent.SessionSpec{
		Bot:   agent.Bot{Name: "mira"},
		Home:  &agent.Home{Instructions: "Keep the release notes short."},
		Model: agent.Model{BaseURL: "https://gateway.place.test/v1", KeyFile: bot.ModelKeyPath},
		Tools: []agent.Tool{{Name: tool, URL: "https://tools.place.test/" + tool, TokenFile: bot.ToolTokenPath(tool)}},
	}
	status, body := p.call(http.MethodPut, "sessions/bot", spec)
	require.Equal(t, http.StatusCreated, status, string(body))
	status, body = p.call(http.MethodPost, "sessions/bot/tasks", agent.TaskRequest{ID: "002", Input: []agent.Input{{Text: agentfake.HoldText}}})
	require.Equal(t, http.StatusAccepted, status, string(body))
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), "write the release notes")
	env := &environments{}
	driver := runDriverWith(t, p, inbox, env, &logs{})

	p.awaitHeldRead()
	assert.Zero(t, env.asked.Load(), "001 was asked for while 002 ran")

	status, body = p.call(http.MethodPost, "sessions/bot/tasks/002/stop", nil)
	require.Equal(t, http.StatusAccepted, status, string(body))
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	assert.Positive(t, env.asked.Load())
}

// The regression of the #1299 review's F1: an earlier process gave 002 and ended; a new message 001
// sorts before it.
func TestDriver_SeesATaskEndedWhileAnotherWasRefusedBusyAndWaitsOnTheRunningOne(t *testing.T) {
	p := startAdapter(t)
	spec := agent.SessionSpec{
		Bot:   agent.Bot{Name: "mira"},
		Home:  &agent.Home{Instructions: "Keep the release notes short."},
		Model: agent.Model{BaseURL: "https://gateway.place.test/v1", KeyFile: bot.ModelKeyPath},
		Tools: []agent.Tool{{Name: tool, URL: "https://tools.place.test/" + tool, TokenFile: bot.ToolTokenPath(tool)}},
	}
	status, body := p.call(http.MethodPut, "sessions/bot", spec)
	require.Equal(t, http.StatusCreated, status, string(body))
	status, body = p.call(http.MethodPost, "sessions/bot/tasks", agent.TaskRequest{ID: "002", Input: []agent.Input{{Text: agentfake.HoldText}}})
	require.Equal(t, http.StatusAccepted, status, string(body))

	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "002"), agentfake.HoldText)
	writeFile(t, filepath.Join(inbox, "001"), "write the release notes")
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, &logs{})

	// 001 is refused busy while 002 runs, and the driver waits on 002's end in the events, not in a
	// back-off.
	p.awaitHeldRead()
	assert.Equal(t, bot.SessionStatus{State: agent.SessionWorking}, driver.Status())
	assert.Empty(t, backoffs(waits), "the running task is waited on in a back-off")
	status, body = p.call(http.MethodPost, "sessions/bot/tasks/002/stop", nil)
	require.Equal(t, http.StatusAccepted, status, string(body))
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return driver.Status().Stopped == 1 }, 5*time.Second, time.Millisecond,
		"002's taskDone was read past while 001 was current: %+v", driver.Status())
	assert.Equal(t, &bot.TaskStatus{ID: "002", Outcome: agent.OutcomeStopped}, driver.Status().LastTask)
	var done []string
	for _, event := range p.events() {
		if event.Type == agent.EventTaskDone {
			done = append(done, event.Task+" "+string(event.Outcome))
		}
	}
	assert.Equal(t, []string{"002 stopped", "001 completed"}, done, "001 ran, after 002, and 002 ran once")
	// The status counts a message before its file is taken away.
	require.Eventually(t, func() bool { left, err := os.ReadDir(inbox); return err == nil && len(left) == 0 }, 5*time.Second, time.Millisecond)
}

func TestDriver_HasTheTokensWrittenAgainAndGivesTheTaskToAnAdapterRestartedWhileItRan(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), agentfake.HoldText)
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, &logs{})
	working := func() bool { s, ok := p.session(); return ok && s.State == agent.SessionWorking }
	require.Eventually(t, working, 5*time.Second, time.Millisecond)
	assert.Zero(t, p.rewritten(), "control: no rewrite while the adapter takes its token")

	// The adapter container restarts: its token directory is empty, its session gone, and the dial
	// still answers.
	p.restart("restarted-adapter-token-0123456789abcdef")
	require.Eventually(t, func() bool { return p.rewritten() > 0 }, 5*time.Second, time.Millisecond,
		"the adapter refuses its token, and the tokens are not written again")
	require.Eventually(t, working, 5*time.Second, time.Millisecond, "the task is not given to the restarted adapter")
	for _, wait := range backoffs(waits) {
		assert.LessOrEqual(t, wait, 2*time.Second, "the restart is found after a back-off, not the 40 minutes the tokens stand")
	}
	var tasks []string
	for _, event := range p.events() {
		tasks = append(tasks, event.Task+" "+string(event.Type))
	}
	assert.Equal(t, []string{"001 message"}, tasks, "the restarted adapter's session runs the task again")

	status, body := p.call(http.MethodPost, "sessions/bot/tasks/001/stop", nil)
	require.Equal(t, http.StatusAccepted, status, string(body))
	require.Eventually(t, func() bool { return driver.Status().Stopped == 1 }, 5*time.Second, time.Millisecond)
}

func TestDriver_TriesTheTokenBeingWrittenWhereTheAdapterRefusesTheOneWritten(t *testing.T) {
	p := startAdapter(t)
	p.mu.Lock()
	p.written, p.writing = "a-token-the-adapter-no-longer-holds", adapterToken
	p.mu.Unlock()
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), "write the release notes")
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	assert.Zero(t, p.rewritten(), "a token the adapter holds was answered, and no rewrite was asked")

	// Control: with no token being written, the adapter's refusal asks for a rewrite.
	q := startAdapter(t)
	q.mu.Lock()
	q.written = "a-token-the-adapter-no-longer-holds"
	q.mu.Unlock()
	runDriver(t, q, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, &logs{})
	require.Eventually(t, func() bool { return q.rewritten() > 0 }, 5*time.Second, time.Millisecond)
}

func TestDriver_LogsAndReportsNoneOfTheAdaptersMessage(t *testing.T) {
	p := startAdapter(t)
	p.refuseInfo.Store(true)
	out := &logs{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, out)

	require.Eventually(t, func() bool { return strings.Contains(out.String(), "503 internal") }, 5*time.Second, time.Millisecond,
		"control: the refusal is logged, by its status and code")
	assert.NotContains(t, out.String(), refusalMarker)
	status, err := json.Marshal(driver.Status())
	require.NoError(t, err)
	assert.Equal(t, bot.ReasonAdapterUnavailable, driver.Status().Reason)
	assert.NotContains(t, string(status), refusalMarker)
}

func TestDriver_RejectsAMessageWhoseTaskTheAdapterRefusesThreeTimesAndGoesOn(t *testing.T) {
	p := startAdapter(t)
	spec := agent.SessionSpec{
		Bot:   agent.Bot{Name: "mira"},
		Home:  &agent.Home{Instructions: "Keep the release notes short."},
		Model: agent.Model{BaseURL: "https://gateway.place.test/v1", KeyFile: bot.ModelKeyPath},
		Tools: []agent.Tool{{Name: tool, URL: "https://tools.place.test/" + tool, TokenFile: bot.ToolTokenPath(tool)}},
	}
	status, body := p.call(http.MethodPut, "sessions/bot", spec)
	require.Equal(t, http.StatusCreated, status, string(body))
	// 001 was given with other content: its name was used again.
	status, body = p.call(http.MethodPost, "sessions/bot/tasks", agent.TaskRequest{ID: "001", Input: []agent.Input{{Text: "earlier content"}}})
	require.Equal(t, http.StatusAccepted, status, string(body))
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001"), "other content")
	writeFile(t, filepath.Join(inbox, "002"), "write the release notes")
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond,
		"the message after a refused one is not given")
	assert.Equal(t, 1, driver.Status().Rejected)
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second}, backoffs(waits), "two refusals waited, the third rejected")
	assert.FileExists(t, filepath.Join(inbox, ".001.rejected"), "the rejected message is set aside")
	assert.NoFileExists(t, filepath.Join(inbox, "001"))
}

// script is a MessageSource that answers its steps in turn, then waits, and records how it was asked.
type script struct {
	mu      sync.Mutex
	steps   []step
	asking  int
	mostAsk int
	out     *bot.Message
	early   int
	done    []string
}

type step struct {
	message bot.Message
	err     error
}

func (s *script) Next(ctx context.Context) (bot.Message, error) {
	s.mu.Lock()
	s.asking++
	s.mostAsk = max(s.mostAsk, s.asking)
	if s.out != nil {
		s.early++
	}
	if len(s.steps) == 0 {
		s.asking--
		s.mu.Unlock()
		<-ctx.Done()
		return bot.Message{}, ctx.Err()
	}
	next := s.steps[0]
	s.steps = s.steps[1:]
	if next.err == nil {
		s.out = &next.message
	}
	s.asking--
	s.mu.Unlock()
	return next.message, next.err
}

func (s *script) Done(_ context.Context, m bot.Message, outcome agent.Outcome) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out = nil
	s.done = append(s.done, m.ID+" "+string(outcome))
	return nil
}

func (s *script) record() (done []string, mostAsk, early int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.done...), s.mostAsk, s.early
}

func TestDriver_PollsItsSourceOneMessageAtATimeAndNoSoonerThanItsRetryAfter(t *testing.T) {
	p := startAdapter(t)
	source := &script{steps: []step{
		{err: &bot.RetryLater{After: 7 * time.Second}},
		{err: &bot.RetryLater{After: 90 * time.Second}},
		{message: bot.Message{ID: "m-1", Content: bot.Instruction("write the release notes")}},
		{err: errors.New("the mailbox is unreachable")},
		{message: bot.Message{ID: "not a task id", Content: bot.Instruction("skipped")}},
		{message: bot.Message{ID: "m-2", Content: bot.Instruction("and the patch notes")}},
	}}
	waits := &sleeps{}
	driver := runDriverOn(t, p, driverBot(agentfake.Harness), source, waits, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond)
	done, mostAsk, early := source.record()
	assert.Equal(t, []string{"m-1 completed", "not a task id rejected", "m-2 completed"}, done)
	assert.Equal(t, 1, mostAsk, "two polls at once")
	assert.Zero(t, early, "a poll before the last message was done")
	assert.Equal(t, []time.Duration{7 * time.Second, 60 * time.Second, time.Second}, backoffs(waits),
		"Retry-After waited as asked, at most 60 seconds, and a failure from a second")
	var tasks []string
	for _, event := range p.events() {
		if event.Type == agent.EventTaskDone {
			tasks = append(tasks, event.Task)
		}
	}
	assert.Equal(t, []string{"m-1", "m-2"}, tasks, "each task's identifier is its message's")
}

func TestDriver_NamesAToolsTrustFileToAnAdapterThatKnowsTheMemberAlone(t *testing.T) {
	for name, c := range map[string]struct {
		release, trust, want string
	}{
		"an adapter of 0.3.0, given a trust":  {"0.3.0", "a root", bot.ToolTrustPath(tool)},
		"an adapter of 1.0.0, given a trust":  {"1.0.0", "a root", bot.ToolTrustPath(tool)},
		"an adapter of 0.2.0, given a trust":  {"0.2.0", "a root", ""},
		"an adapter of 0.3.0, given no trust": {"0.3.0", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&c.release)
			p.space.Tools[0].Trust = c.trust
			runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, &logs{})
			require.Eventually(t, func() bool { _, opened := p.session(); return opened }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			require.Len(t, session.Spec.Tools, 1)
			assert.Equal(t, c.want, session.Spec.Tools[0].TrustFile)
		})
	}
}

func TestDriver_NamesAToolAtASocketToAnAdapterThatKnowsTheMemberAlone(t *testing.T) {
	for release, named := range map[string]bool{"0.7.0": true, "1.0.0": true, "0.6.0": false} {
		t.Run(release, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&release)
			p.space.Tools = append(p.space.Tools, access.Tool{Name: "hub", Socket: "/run/garam-tools/hub"})
			runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, &logs{})
			require.Eventually(t, func() bool { _, opened := p.session(); return opened }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			want := []agent.Tool{{Name: tool, URL: p.space.Tools[0].URL, TokenFile: bot.ToolTokenPath(tool)}}
			if named {
				want = append(want, agent.Tool{Name: "hub", Socket: "/run/garam-tools/hub", TokenFile: bot.ToolTokenPath("hub")})
			}
			assert.Equal(t, want, session.Spec.Tools)
		})
	}
}

func TestDriver_NamesTheBotsModelInItsSessionAndNoneWhereItNamesNone(t *testing.T) {
	for name, c := range map[string]struct {
		model     string
		userLogin bool
		// gateway is a PC's workspace that names a model, at an llm secret it binds (LINK-6).
		gateway bool
		want    string
	}{
		"through the gateway":       {model: "claude-opus-5-5", want: "claude-opus-5-5"},
		"with the user's own login": {model: "claude-sonnet-5-5", userLogin: true, want: "claude-sonnet-5-5"},
		"none, the harness's own":   {want: ""},
		"none with the login":       {userLogin: true, want: ""},
		"a PC's LLM gateway":        {model: "claude-opus-5-5", userLogin: true, gateway: true, want: "claude-opus-5-5"},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			if c.userLogin && !c.gateway {
				// A PC's workspace names no model where its harness reaches it by the login.
				p.space.Model = access.Model{}
			}
			b := driverBot(agentfake.Harness)
			b.Spec.Agent.Model = c.model
			driver, err := bot.NewDriver(bot.DriverConfig{
				Bot: b, Place: p, Messages: newFakeMailbox(), UserLogin: c.userLogin, Sleep: (&sleeps{}).sleep,
			})
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); driver.Run(ctx) }()
			defer func() { cancel(); <-done }()
			require.Eventually(t, func() bool { _, ok := p.session(); return ok }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			assert.Equal(t, c.want, session.Spec.Model.Name)
			assert.Equal(t, c.userLogin && !c.gateway, session.Spec.Model.UserLogin)
			if c.gateway {
				assert.Equal(t, p.space.Model.BaseURL, session.Spec.Model.BaseURL)
				assert.Equal(t, bot.ModelKeyPath, session.Spec.Model.KeyFile)
			}
		})
	}
}

// A PC whose daemon has no login folder gets a workspace that names no model.
func TestDriver_AsksForNoSessionWhereThereIsNeitherAModelNorALogin(t *testing.T) {
	p := startAdapter(t)
	p.space.Model = access.Model{}
	out := &logs{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, out)

	require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonAdapterUnavailable },
		5*time.Second, time.Millisecond)
	// Long enough for many of the driver's polls, which here wait no time.
	time.Sleep(200 * time.Millisecond)
	_, opened := p.session()
	assert.False(t, opened)
	assert.Equal(t, 1, strings.Count(out.String(), "level=WARN"), out.String())

	// Control: the same workspace gets its session where there is a login.
	signed := startAdapter(t)
	signed.space.Model = access.Model{}
	control, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: signed, Messages: newFakeMailbox(), UserLogin: true,
		Sleep: (&sleeps{}).sleep,
	})
	require.NoError(t, err)
	runUntilCleanup(t, control)
	require.Eventually(t, func() bool { _, ok := signed.session(); return ok }, 5*time.Second, time.Millisecond)
}

func TestDriver_AsksForTheUsersOwnLoginOfAnAdapterThatKnowsItAlone(t *testing.T) {
	for release, opens := range map[string]bool{"0.4.0": true, "1.0.0": true, "0.3.0": false} {
		t.Run(release, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&release)
			p.space.Model = access.Model{}
			driver, err := bot.NewDriver(bot.DriverConfig{
				Bot: driverBot(agentfake.Harness), Place: p, Messages: newFakeMailbox(), UserLogin: true, Sleep: (&sleeps{}).sleep,
			})
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { defer close(done); driver.Run(ctx) }()
			defer func() { cancel(); <-done }()
			opened := func() bool { _, ok := p.session(); return ok }
			if !opens {
				// Long enough for an adapter that is asked to open it; the other releases do in less.
				time.Sleep(200 * time.Millisecond)
				assert.False(t, opened())
				return
			}
			require.Eventually(t, opened, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			assert.Equal(t, agent.Model{UserLogin: true}, session.Spec.Model)
		})
	}
}

func TestDriver_NamesEachPresentedServiceToAnAdapterThatAnswersIt(t *testing.T) {
	declared := v1alpha1.ServicePermission{Name: "codehub", Server: "https://codehub.place.test", Audience: "codehub"}
	named := []agent.Service{{Name: "codehub", URL: declared.Server, Placeholder: "{sandbox-route:codehub}"}}
	reaches := map[string]string{"codehub": "{sandbox-route:codehub}"}
	for name, c := range map[string]struct {
		release   string
		serves    []string
		presented []v1alpha1.ServicePermission
		want      []agent.Service
		reached   map[string]string
	}{
		"an adapter of 0.12.0 answering it":             {"0.12.0", []string{"codehub"}, []v1alpha1.ServicePermission{declared}, named, reaches},
		"an adapter of 0.11.0, which asks a token file": {"0.11.0", []string{"codehub"}, []v1alpha1.ServicePermission{declared}, nil, reaches},
		"an adapter that does not answer it":            {"0.12.0", nil, []v1alpha1.ServicePermission{declared}, nil, reaches},
		"a service the place does not present":          {"0.12.0", []string{"codehub"}, nil, nil, reaches},
		"a place that reaches it by no route":           {"0.12.0", []string{"codehub"}, []v1alpha1.ServicePermission{declared}, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&c.release)
			p.serves, p.services = c.serves, c.presented
			p.space.Services = c.reached
			runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, &logs{})
			require.Eventually(t, func() bool { _, opened := p.session(); return opened }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			assert.Equal(t, c.want, session.Spec.Services)
		})
	}
}

// What the controller calls the bot goes to a body's adapter that takes it, and to no other (IDENT-1).
func TestDriver_NamesTheBotsIdentityToABodysAdapterThatTakesIt(t *testing.T) {
	answered := &access.Identity{Name: "mira", Owner: "Acme"}
	for name, c := range map[string]struct {
		harness, release string
		want             *agent.Identity
	}{
		"a body of 0.25.0": {"adam", "0.25.0", &agent.Identity{Name: "mira", Owner: "Acme"}},
		"an earlier body":  {"adam", "0.24.0", nil},
		"another harness":  {agentfake.Harness, "0.25.0", nil},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			p.harness = c.harness
			p.release.Store(&c.release)
			p.space.Identity = answered
			runDriver(t, p, driverBot(c.harness), t.TempDir(), &sleeps{}, &logs{})
			require.Eventually(t, func() bool { _, opened := p.session(); return opened }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			assert.Equal(t, c.want, session.Spec.Identity)
		})
	}
}

// tasksGiven answers the task requests the adapter was given, in order.
func (p *adapterPlace) tasksGiven() []agent.TaskRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]agent.TaskRequest(nil), p.given...)
}

// envValue stands for a secret the Bot's owner granted, which no log line may carry.
const envValue = "granted-secret-value-2b9e"

// environments answers each message's environment as interface 9's server would, failing while fail
// is set.
type environments struct {
	byMessage map[string]map[string]string
	fail      atomic.Bool
	// done is set once the place ended the message, as one its client forgot.
	done  atomic.Bool
	asked atomic.Int32
}

func (e *environments) Environment(_ context.Context, message string) (map[string]string, error) {
	e.asked.Add(1)
	if e.fail.Load() {
		return nil, errors.New("the hosting server answered 503 internal")
	}
	if e.done.Load() {
		return nil, bot.ErrMessageDone
	}
	return e.byMessage[message], nil
}

// runDriverWith runs a Driver of b at p, its messages from the inbox and their environments from
// env, until the test ends.
func runDriverWith(t *testing.T, p *adapterPlace, inbox string, env bot.EnvironmentSource, out *logs) *bot.Driver {
	t.Helper()
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(out, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Environments: env, Sleep: waits.sleep, Logger: logger,
		Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	return driver
}

func TestDriver_GivesEachTaskItsOwnMessagesEnvironmentAndLogsNoValue(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "use the key")
	writeFile(t, filepath.Join(inbox, "task-2"), "the key was taken back")
	out := &logs{}
	env := &environments{byMessage: map[string]map[string]string{"task-1": {"API_KEY": envValue}}}
	driver := runDriverWith(t, p, inbox, env, out)

	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond)
	given := p.tasksGiven()
	require.Len(t, given, 2)
	assert.Equal(t, "task-1", given[0].ID)
	assert.Equal(t, map[string]string{"API_KEY": envValue}, given[0].Environment)
	assert.Equal(t, "task-2", given[1].ID)
	assert.Empty(t, given[1].Environment, "the next message, given none, has none: a grant taken back reaches no later task")
	assert.NotContains(t, out.String(), envValue, "no log line carries a value")
	assert.NotContains(t, fmt.Sprint(driver.Status()), envValue, "the status carries no value")
}

func TestDriver_GivesNoTaskWhileItsEnvironmentIsNotAnswered(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "use the key")
	out := &logs{}
	env := &environments{byMessage: map[string]map[string]string{"task-1": {"API_KEY": envValue}}}
	env.fail.Store(true)
	driver := runDriverWith(t, p, inbox, env, out)

	require.Eventually(t, func() bool { return env.asked.Load() >= 2 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, bot.ReasonSourceUnavailable, driver.Status().Reason)
	assert.Empty(t, p.tasksGiven(), "a task whose environment is not read is not given without it")

	env.fail.Store(false)
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	given := p.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, map[string]string{"API_KEY": envValue}, given[0].Environment)
}

// A message held while its environment was not answered is deleted by its sender before it is.
func TestDriver_DropsAMessageThePlaceEndedWhileItWaited(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "deleted while waiting")
	env := &environments{}
	env.fail.Store(true)
	driver := runDriverWith(t, p, inbox, env, &logs{})
	require.Eventually(t, func() bool { return env.asked.Load() >= 1 }, 5*time.Second, time.Millisecond)

	env.done.Store(true)
	env.fail.Store(false)

	require.Eventually(t, func() bool { return driver.Status().Stopped == 1 }, 5*time.Second, time.Millisecond)
	assert.Empty(t, p.tasksGiven())
	assert.NoFileExists(t, filepath.Join(inbox, "task-1"))
}

func TestDriver_RejectsAMessageWithAnEnvironmentAnAdapterBefore080CannotTake(t *testing.T) {
	p := startAdapter(t)
	release := "0.7.0"
	p.release.Store(&release)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "use the key")
	writeFile(t, filepath.Join(inbox, "task-2"), "no key")
	out := &logs{}
	env := &environments{byMessage: map[string]map[string]string{"task-1": {"API_KEY": envValue}}}
	driver := runDriverWith(t, p, inbox, env, out)

	require.Eventually(t, func() bool {
		status := driver.Status()
		return status.Rejected == 1 && status.Completed == 1
	}, 5*time.Second, time.Millisecond)
	given := p.tasksGiven()
	require.Len(t, given, 1, "the message with an environment is never given without it")
	assert.Equal(t, "task-2", given[0].ID, "control: a message with none is given to the earlier adapter")
	assert.NotContains(t, out.String(), envValue)
}

// fileSources answers where each message's files are put, as interface 9's server would, failing
// while fail is set and answering ErrNoHome for a message in noHome.
type fileSources struct {
	byMessage map[string][]hosting.MessageFile
	noHome    map[string]bool
	fail      atomic.Bool
	asked     atomic.Int32
}

func (f *fileSources) Files(_ context.Context, message string) ([]hosting.MessageFile, error) {
	f.asked.Add(1)
	switch {
	case f.fail.Load():
		return nil, errors.New("the hosting server answered 503 internal")
	case f.noHome[message]:
		return nil, bot.ErrNoHome
	}
	return f.byMessage[message], nil
}

func runFilesDriver(t *testing.T, p *adapterPlace, inbox string, files bot.FileSource) *bot.Driver {
	t.Helper()
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Files: files, Sleep: waits.sleep, Logger: logger,
		Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	return driver
}

func TestDriver_TellsTheHarnessWhereTheMessagesFilesAre(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "read the notes")
	writeFile(t, filepath.Join(inbox, "task-2"), "no files")
	files := &fileSources{byMessage: map[string][]hosting.MessageFile{"task-1": {
		{Name: "notes.txt", Type: "text/plain", Size: 12, Path: hosting.FilePath("task-1", "notes.txt")},
		{Name: "data.bin", Size: 3, Path: hosting.FilePath("task-1", "data.bin")},
	}}}
	driver := runFilesDriver(t, p, inbox, files)

	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond)
	given := p.tasksGiven()
	require.Len(t, given, 2)
	require.Len(t, given[0].Input, 2, "the message's own input, and a note of its files")
	assert.Equal(t, "read the notes", given[0].Input[0].Text)
	assert.Equal(t, "The message carries these files, put in your workspace:\n"+
		"- /workspace/attachments/task-1/notes.txt (12 bytes, text/plain)\n"+
		"- /workspace/attachments/task-1/data.bin (3 bytes)", given[0].Input[1].Text)
	assert.Len(t, given[1].Input, 1, "a message with no file is given as before")
}

func TestDriver_GivesNoTaskWhileItsFilesAreNotPut(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "read the notes")
	files := &fileSources{byMessage: map[string][]hosting.MessageFile{"task-1": {
		{Name: "notes.txt", Size: 12, Path: hosting.FilePath("task-1", "notes.txt")},
	}}}
	files.fail.Store(true)
	driver := runFilesDriver(t, p, inbox, files)

	require.Eventually(t, func() bool { return files.asked.Load() >= 2 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, bot.ReasonSourceUnavailable, driver.Status().Reason)
	assert.Empty(t, p.tasksGiven(), "a task whose files are not put is not given without them")

	files.fail.Store(false)
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	require.Len(t, p.tasksGiven(), 1)
}

func TestDriver_RejectsAMessageWhoseBotHasNoWorkspaceForItsFiles(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "read the notes")
	files := &fileSources{noHome: map[string]bool{"task-1": true}}
	driver := runFilesDriver(t, p, inbox, files)

	require.Eventually(t, func() bool { return driver.Status().Rejected == 1 }, 5*time.Second, time.Millisecond)
	assert.Empty(t, p.tasksGiven(), "the message is never given without its files")
}

func runWorkerModelDriver(t *testing.T, p *adapterPlace, model string) *bot.Driver {
	t.Helper()
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "work")
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	b := driverBot(agentfake.Harness)
	b.Spec.Agent.Model = "session-model"
	b.Spec.Agent.WorkerModel = model
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: b, Place: p, Sleep: waits.sleep, Logger: logger,
		Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	return driver
}

func TestDriver_GivesEachTaskTheBotsWorkerModel(t *testing.T) {
	for name, want := range map[string]string{"names one": "claude-haiku-5-5", "names none": ""} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			driver := runWorkerModelDriver(t, p, want)

			require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
			given := p.tasksGiven()
			require.Len(t, given, 1)
			assert.Equal(t, want, given[0].Model)
			session, _ := p.session()
			assert.Equal(t, "session-model", session.Spec.Model.Name, "the session keeps the Bot's own model")
		})
	}
}

// The place names the models its route is for: the Bot runs what it declares where that is one of them, and the
// first otherwise, in its session and in a task alike (interface 7's WS-1).
func TestDriver_RunsAModelTheRouteIsFor(t *testing.T) {
	for name, c := range map[string]struct {
		runs          []string
		worker        string
		session, task string
	}{
		"neither is one of them":      {runs: []string{"our-opus", "our-haiku"}, worker: "claude-haiku-5-5", session: "our-opus", task: "our-opus"},
		"the session's is":            {runs: []string{"our-opus", "session-model"}, session: "session-model"},
		"the task's is":               {runs: []string{"our-opus", "our-haiku"}, worker: "our-haiku", session: "our-opus", task: "our-haiku"},
		"the route names none of its": {worker: "claude-haiku-5-5", session: "session-model", task: "claude-haiku-5-5"},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			p.space.Model.Runs = c.runs
			driver := runWorkerModelDriver(t, p, c.worker)

			require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
			assert.Equal(t, c.task, p.tasksGiven()[0].Model)
			session, _ := p.session()
			assert.Equal(t, c.session, session.Spec.Model.Name)
		})
	}
}

func TestDriver_NamesTheCloudToAnAdapterThatAsksOne(t *testing.T) {
	for release, takes := range map[string]bool{"0.23.0": true, "0.22.0": false} {
		t.Run(release, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&release)
			p.space.Model = access.Model{BaseURL: "https://cloud.example/v1", Cloud: &access.Cloud{API: access.CloudVertex, Region: "global", Project: "our-project"}}
			driver := runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, &logs{})

			if !takes {
				require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonAdapterUnavailable }, 5*time.Second, time.Millisecond)
				_, opened := p.session()
				assert.False(t, opened)
				return
			}
			require.Eventually(t, func() bool { _, ok := p.session(); return ok }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			assert.Equal(t, "https://cloud.example/v1", session.Spec.Model.BaseURL)
			assert.Equal(t, &agent.Cloud{API: agent.CloudVertex, Region: "global", Project: "our-project"}, session.Spec.Model.Cloud)
		})
	}
}

// An owner who renames a deployment, or gives the Bot another key, does so while its session is open.
func TestDriver_OpensTheSessionAgainForAnotherModelOfThePlaceBeforeTheNextTask(t *testing.T) {
	const url = "https://gateway.place.test/v1"
	for name, c := range map[string]struct {
		now   access.Model
		model string
		again bool
	}{
		"another deployment":           {now: access.Model{BaseURL: url, Runs: []string{"newer"}}, model: "newer", again: true},
		"another route":                {now: access.Model{BaseURL: "https://other.place.test", Runs: []string{"our-opus"}}, model: "our-opus", again: true},
		"one more, and the same first": {now: access.Model{BaseURL: url, Runs: []string{"our-opus", "newer"}}, model: "our-opus"},
		"a login":                      {model: "our-opus"},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			p.space.Model.Runs = []string{"our-opus"}
			inbox, output := t.TempDir(), &logs{}
			writeFile(t, filepath.Join(inbox, "task-1"), "work")
			driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, output)
			require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)

			moved := p.space
			moved.Model = c.now
			p.moved.Store(&moved)
			writeFile(t, filepath.Join(inbox, "task-2"), "work")

			require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			assert.Equal(t, c.model, session.Spec.Model.Name)
			if c.now.BaseURL != "" {
				assert.Equal(t, c.now.BaseURL, session.Spec.Model.BaseURL)
			}
			opened := 1
			if c.again {
				opened = 2
			}
			assert.Equal(t, opened, strings.Count(output.String(), "session opened"))
			assert.Len(t, p.tasksGiven(), 2, "each is given once")
		})
	}
}

func TestDriver_SendsTheBotsHomeToAnAdapterOfRelease0_9_0AndItsInstructionsToAnEarlierOne(t *testing.T) {
	for release, home := range map[string]bool{"0.9.0": true, "1.0.0": true, "0.8.0": false} {
		t.Run(release, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&release)
			runDriver(t, p, driverBot(agentfake.Harness), t.TempDir(), &sleeps{}, &logs{})

			require.Eventually(t, func() bool { _, ok := p.session(); return ok }, 5*time.Second, time.Millisecond)
			session, _ := p.session()
			if home {
				assert.Equal(t, &agent.Home{Instructions: "Keep the release notes short."}, session.Spec.Home)
				assert.Empty(t, session.Spec.Instructions, "the instructions are the home's")
			} else {
				assert.Nil(t, session.Spec.Home)
				assert.Equal(t, "Keep the release notes short.", session.Spec.Instructions)
			}
		})
	}
}

func TestDriver_FillsTheHomeWithTheSoulInstructionsAndConfigTheBotDeclares(t *testing.T) {
	p := startAdapter(t)
	release := "0.9.0"
	p.release.Store(&release)
	bot := driverBot(agentfake.Harness)
	bot.Spec.Persona.Soul = "Calm and exact."
	bot.Spec.Persona.Config = []v1alpha1.ConfigFile{
		{Path: "CLAUDE.md", Content: "Answer in English."},
		{Path: "skills/review/SKILL.md", Content: "Review the diff."},
	}
	runDriver(t, p, bot, t.TempDir(), &sleeps{}, &logs{})

	require.Eventually(t, func() bool { _, ok := p.session(); return ok }, 5*time.Second, time.Millisecond)
	session, _ := p.session()
	assert.Equal(t, &agent.Home{
		Soul:         "Calm and exact.",
		Instructions: "Keep the release notes short.",
		Config: []agent.HomeFile{
			{Path: "CLAUDE.md", Content: "Answer in English."},
			{Path: "skills/review/SKILL.md", Content: "Review the diff."},
		},
	}, session.Spec.Home)
}

func TestDriver_GivesAnAdapterBefore090TheSoulAheadOfTheInstructions(t *testing.T) {
	p := startAdapter(t)
	release := "0.8.0"
	p.release.Store(&release)
	bot := driverBot(agentfake.Harness)
	bot.Spec.Persona.Soul = "Calm and exact."
	runDriver(t, p, bot, t.TempDir(), &sleeps{}, &logs{})

	require.Eventually(t, func() bool { _, ok := p.session(); return ok }, 5*time.Second, time.Millisecond)
	session, _ := p.session()
	assert.Nil(t, session.Spec.Home)
	assert.Equal(t, "Calm and exact.\n\nKeep the release notes short.", session.Spec.Instructions)
}

func TestDriver_OpensNoSessionAtAnAdapterBefore090ForABotThatDeclaresConfig(t *testing.T) {
	p := startAdapter(t)
	release := "0.8.0"
	p.release.Store(&release)
	b := driverBot(agentfake.Harness)
	b.Spec.Persona.Config = []v1alpha1.ConfigFile{{Path: "CLAUDE.md", Content: "Answer in English."}}
	driver := runDriver(t, p, b, t.TempDir(), &sleeps{}, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonAdapterUnavailable }, 5*time.Second, time.Millisecond)
	_, opened := p.session()
	assert.False(t, opened, "the Bot does not run without its configuration")
}

func TestDriver_RejectsAMessageAnAdapterBefore080CannotGiveAWorkerModel(t *testing.T) {
	p := startAdapter(t)
	release := "0.7.0"
	p.release.Store(&release)
	driver := runWorkerModelDriver(t, p, "claude-haiku-5-5")

	require.Eventually(t, func() bool { return driver.Status().Rejected == 1 }, 5*time.Second, time.Millisecond)
	assert.Empty(t, p.tasksGiven(), "the task is never run on another model")
}

func TestDriver_RejectsAMessageWhoseIdentifierIsNoSafeWorktreeNameWithoutGivingIt(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "a..b"), "an identifier that holds ..")
	writeFile(t, filepath.Join(inbox, "b-ok"), "a safe one")
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, &logs{})

	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	for _, event := range p.events() {
		assert.NotEqual(t, "a..b", event.Task, "the unsafe task is never given")
	}
	assert.FileExists(t, filepath.Join(inbox, ".a..b.rejected"))
}

func confinedDriver(t *testing.T, p *adapterPlace, messages ...string) *bot.Driver {
	t.Helper()
	inbox := t.TempDir()
	for _, id := range messages {
		writeFile(t, filepath.Join(inbox, id), "work")
	}
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	b := driverBot(agentfake.Harness)
	b.Spec.Agent.Confined = true
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: b, Place: p, Sleep: waits.sleep, Logger: logger,
		Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	return driver
}

func TestDriver_AConfinedBotsTasksAreTurnsOfOneConversationInAConfinedSession(t *testing.T) {
	p := startAdapter(t)
	driver := confinedDriver(t, p, "task-1", "task-2")

	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond)
	session, _ := p.session()
	assert.True(t, session.Spec.Confined)
	given := p.tasksGiven()
	require.Len(t, given, 2)
	assert.NotEmpty(t, given[0].Conversation)
	assert.Equal(t, given[0].Conversation, given[1].Conversation)
}

func TestDriver_OpensNoSessionOfAConfinedBotAtAnAdapterThatConfinesNone(t *testing.T) {
	p := startAdapter(t)
	release := "0.14.0"
	p.release.Store(&release)
	driver := confinedDriver(t, p, "task-1")

	require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonAdapterUnavailable }, 5*time.Second, time.Millisecond)
	_, opened := p.session()
	assert.False(t, opened)
	assert.Empty(t, p.tasksGiven())
}

func TestDriver_HandsOnTheSuggestionOfAMessageWhoseRecordAsksForOne(t *testing.T) {
	for name, c := range map[string]struct {
		release string
		asked   bool
	}{
		"an adapter of this release":  {release: agent.SpecRelease, asked: true},
		"a 0.17.0 adapter, not asked": {release: "0.17.0"},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&c.release)
			inbox := t.TempDir()
			records := bot.NewMessageRecords(t.TempDir())
			for _, id := range []string{"task-1", "task-2"} {
				require.NoError(t, records.Create(id, time.Now()))
				writeFile(t, filepath.Join(inbox, id), "work")
			}
			require.NoError(t, records.AsksSuggestion("task-1"))
			var mu sync.Mutex
			handed := map[string]string{}
			waits := &sleeps{}
			out := &logs{}
			logger := slog.New(slog.NewTextHandler(out, nil))
			driver, err := bot.NewDriver(bot.DriverConfig{
				Bot: driverBot(agentfake.Harness), Place: p, Records: records, Sleep: waits.sleep, Logger: logger,
				Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
				Suggestions: func(_ context.Context, message, text string) error {
					record, err := records.Get(message)
					if err != nil || record.Outcome != "" {
						return errors.New("handed on after the message was done")
					}
					mu.Lock()
					defer mu.Unlock()
					handed[message] = text
					return nil
				},
			})
			require.NoError(t, err)
			runUntilCleanup(t, driver)

			require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 5*time.Second, time.Millisecond)
			require.Eventually(t, func() bool {
				record, err := records.Get("task-2")
				return err == nil && record.Outcome != ""
			}, 5*time.Second, time.Millisecond)
			mu.Lock()
			defer mu.Unlock()
			if c.asked {
				assert.Equal(t, map[string]string{"task-1": agentfake.Suggestion}, handed)
			} else {
				assert.Empty(t, handed)
			}
			assert.NotContains(t, out.String(), agentfake.Suggestion)
		})
	}
}

func TestDriver_GivesAMessagesConversationAndWhatWasSaidEarlier_MSG16(t *testing.T) {
	const chat = "KRUGKIDROVUWG2ZAMJZG653OEB"
	for name, c := range map[string]struct {
		release      string
		conversation string
		earlier      string
		started      bool
	}{
		"an adapter of this release":             {agent.SpecRelease, chat, "the word was plum", true},
		"a 0.18.0 adapter takes no earlier":      {"0.18.0", chat, "", true},
		"a 0.12.0 adapter takes no conversation": {"0.12.0", "", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			p.release.Store(&c.release)
			inbox := t.TempDir()
			records := bot.NewMessageRecords(t.TempDir())
			for _, id := range []string{"task-1", "task-2", "task-3"} {
				require.NoError(t, records.Create(id, time.Now()))
				if id != "task-3" {
					require.NoError(t, records.TurnOf(id, chat, "the word was plum"))
				}
				writeFile(t, filepath.Join(inbox, id), "work")
			}
			waits := &sleeps{}
			logger := slog.New(slog.NewTextHandler(&logs{}, nil))
			driver, err := bot.NewDriver(bot.DriverConfig{
				Bot: driverBot(agentfake.Harness), Place: p, Records: records, Sleep: waits.sleep, Logger: logger,
				Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
			})
			require.NoError(t, err)
			runUntilCleanup(t, driver)
			require.Eventually(t, func() bool { return driver.Status().Completed == 3 }, 5*time.Second, time.Millisecond)

			given := p.tasksGiven()
			require.Len(t, given, 3)
			assert.Equal(t, c.conversation, given[0].Conversation)
			assert.Equal(t, c.conversation, given[1].Conversation)
			assert.Empty(t, given[2].Conversation, "a message of no conversation, as a mail or a task, is one of its own")
			first, err := records.Get("task-1")
			require.NoError(t, err)
			second, err := records.Get("task-2")
			require.NoError(t, err)
			assert.Equal(t, c.started, first.ConversationStarted)
			assert.False(t, second.ConversationStarted)
			assert.Empty(t, first.Earlier)
			if c.earlier != "" {
				assert.Contains(t, p.events()[1].Text, c.earlier)
			}
		})
	}
}

// forgetsMeanwhile has forget run while the place is asked for the environment of a message.
type forgetsMeanwhile func()

func (f forgetsMeanwhile) Environment(context.Context, string) (map[string]string, error) {
	f()
	return nil, nil
}

func TestDriver_GivesNothingOfAConversationForgottenWhileThePlaceWasAsked_MSG16(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	require.NoError(t, records.Create("task-1", time.Now()))
	require.NoError(t, records.TurnOf("task-1", "KRUGKIDROVUWG2ZAMJZG653OEB", "the word was plum"))
	writeFile(t, filepath.Join(inbox, "task-1"), "work")
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Records: records, Sleep: waits.sleep, Logger: logger,
		Environments: forgetsMeanwhile(func() { assert.NoError(t, records.DropEarlier("task-1")) }),
		Messages:     bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)

	given := p.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, "KRUGKIDROVUWG2ZAMJZG653OEB", given[0].Conversation)
	assert.Empty(t, given[0].Earlier)
}
