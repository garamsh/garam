package bot

import (
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	bottoken "github.com/garamsh/garam/bot/api/bot-token/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// hostingStandIn is a TLS server that records each request and answers what answer says, 204 where it
// is nil. It stands in where a test needs an answer the reference does not give on demand.
type hostingStandIn struct {
	server                *httptest.Server
	trust, credentialFile string
	answer                func(w http.ResponseWriter, r *http.Request)

	mu  sync.Mutex
	got []received
}

type received struct {
	method, path, query, body string
	header                    http.Header
}

func startStandIn(t *testing.T) *hostingStandIn {
	t.Helper()
	s := &hostingStandIn{}
	s.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.got = append(s.got, received{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Clone()})
		answer := s.answer
		s.mu.Unlock()
		if answer == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(s.server.Close)
	dir := t.TempDir()
	s.trust, s.credentialFile = filepath.Join(dir, "ca.pem"), filepath.Join(dir, "credential")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.server.Certificate().Raw})
	require.NoError(t, os.WriteFile(s.trust, certificate, 0o600))
	require.NoError(t, os.WriteFile(s.credentialFile, []byte("credential-1\n"), 0o600))
	return s
}

func (s *hostingStandIn) requests() []received {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

// pathed is the requests of path.
func (s *hostingStandIn) pathed(path string) []received {
	return slices.DeleteFunc(s.requests(), func(r received) bool { return r.path != path })
}

// fakeClock records each wait and moves its own time by it.
type fakeClock struct {
	mu    sync.Mutex
	at    time.Time
	waits []time.Duration
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *fakeClock) sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.at = c.at.Add(d)
	c.waits = append(c.waits, d)
	c.mu.Unlock()
	return ctx.Err()
}

func (s *hostingStandIn) client(t *testing.T, clock *fakeClock) *hostingClient {
	t.Helper()
	client, err := newHostingClient(Options{
		HostingURL: s.server.URL, HostingTrustFile: s.trust, HostingCredentialFile: s.credentialFile,
		Now: clock.now, Sleep: clock.sleep,
	})
	require.NoError(t, err)
	return client
}

// proofOf verifies r's proof by the key it carries, and answers that key's x and the claims.
func proofOf(t *testing.T, r received) (string, map[string]any) {
	t.Helper()
	signed, err := jose.ParseSignedCompact(r.header.Get(hosting.HeaderProof), []jose.SignatureAlgorithm{jose.ES256})
	require.NoError(t, err)
	key := signed.Signatures[0].Header.JSONWebKey
	require.NotNil(t, key)
	require.True(t, key.IsPublic(), "the proof carries the private key")
	payload, err := signed.Verify(key)
	require.NoError(t, err)
	var claims map[string]any
	require.NoError(t, json.Unmarshal(payload, &claims))
	encoded, err := key.MarshalJSON()
	require.NoError(t, err)
	return string(encoded), claims
}

func TestHostingClient_ProvesEachRequestWithTheHostsOwnKeyAndTheCredentialReadAgain(t *testing.T) {
	s := startStandIn(t)
	s.answer = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"cursor":"1","namespace":"game-team","bots":[]}`))
	}
	clock := &fakeClock{at: time.Now()}
	client := s.client(t, clock)

	_, err := client.assignment(t.Context(), "")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(s.credentialFile, []byte("credential-2\n"), 0o600))
	_, err = client.assignment(t.Context(), "1")
	require.NoError(t, err)
	_, err = s.client(t, clock).assignment(t.Context(), "")
	require.NoError(t, err)

	got := s.requests()
	require.Len(t, got, 3)
	assert.Equal(t, "Bearer credential-1", got[0].header.Get("Authorization"))
	assert.Equal(t, "Bearer credential-2", got[1].header.Get("Authorization"), "CRED-1")
	assert.Equal(t, "wait=50", got[0].query)
	assert.Equal(t, "after=1&wait=50", got[1].query)
	first, firstClaims := proofOf(t, got[0])
	second, secondClaims := proofOf(t, got[1])
	other, _ := proofOf(t, got[2])
	assert.Equal(t, first, second, "one key for the host's life")
	assert.NotEqual(t, first, other, "KEY-1: the key is made at start")
	assert.Equal(t, http.MethodGet, secondClaims["htm"])
	assert.Equal(t, s.server.URL+hosting.AssignmentPath, secondClaims["htu"], "PROOF-1: without the query")
	assert.NotEqual(t, firstClaims["jti"], secondClaims["jti"])
	assert.NotEmpty(t, secondClaims["ath"])
	assert.NotEqual(t, firstClaims["ath"], secondClaims["ath"])
	_, err = base64.RawURLEncoding.DecodeString(secondClaims["ath"].(string))
	assert.NoError(t, err)
}

func TestHostingClient_TrustsItsFileAloneAndFollowsNoRedirect(t *testing.T) {
	s, elsewhere := startStandIn(t), startStandIn(t)
	s.answer = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.server.URL+"/taken", http.StatusTemporaryRedirect)
	}
	client := s.client(t, &fakeClock{})
	require.Error(t, client.put(t.Context(), "/report", hosting.Report{}))
	assert.Empty(t, elsewhere.requests(), "a redirect carries the credential nowhere")

	require.NoError(t, os.WriteFile(s.trust, []byte("no certificate"), 0o600))
	before := len(s.requests())
	require.Error(t, client.put(t.Context(), "/report", hosting.Report{}))
	assert.Len(t, s.requests(), before)

	_, err := newHostingClient(Options{HostingURL: "http://hosting.test", HostingTrustFile: "t", HostingCredentialFile: "c"})
	assert.Error(t, err, "T-1: https alone")
}

func TestHostingClient_WaitsAfterA401AndForARetryAfter(t *testing.T) {
	s := startStandIn(t)
	answers := []struct {
		status     int
		retryAfter string
	}{{401, ""}, {401, ""}, {204, ""}, {204, ""}, {429, "5"}, {204, ""}, {503, "3600"}, {204, ""}, {204, ""}}
	s.answer = func(w http.ResponseWriter, _ *http.Request) {
		next := answers[len(s.requests())-1]
		if next.retryAfter != "" {
			w.Header().Set(hosting.HeaderRetryAfter, next.retryAfter)
		}
		w.WriteHeader(next.status)
	}
	clock := &fakeClock{at: time.Now()}
	client := s.client(t, clock)
	var waited [][]time.Duration
	for range answers {
		before := len(clock.waits)
		_ = client.put(t.Context(), "/report", hosting.Report{})
		waited = append(waited, slices.Clone(clock.waits[before:]))
	}
	assert.Equal(t, "[[] [1s] [2s] [] [] [5s] [] [1m0s] []]", fmt.Sprint(waited), "AUTH-2 and REN-1")
}

func newTestReports(t *testing.T, client *hostingClient) *reports {
	t.Helper()
	r := newReports(t.Context(), client, Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: time.Now})
	t.Cleanup(r.close)
	return r
}

func TestReports_SendsABotsTasksInOrderRepeatingOnlyWhatTask3Repeats(t *testing.T) {
	for status, repeated := range map[int]bool{
		401: true, 429: true, 500: true, 503: true, 400: false, 403: false, 404: false,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s := startStandIn(t)
			s.answer = func(w http.ResponseWriter, _ *http.Request) {
				if len(s.requests()) == 1 {
					w.WriteHeader(status)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}
			member := newTestReports(t, s.client(t, &fakeClock{at: time.Now()})).member("mira")
			member.TaskStarted("from Ada", "m-ada")
			member.TaskEnded(TaskDone, []TaskLink{{URL: "https://work.test/1", Title: "one"}})

			want := 2
			if repeated {
				want = 3
			}
			require.Eventually(t, func() bool { return len(s.requests()) == want }, 5*time.Second, time.Millisecond)
			time.Sleep(20 * time.Millisecond)
			got := s.requests()
			require.Len(t, got, want)
			if repeated {
				assert.Equal(t, got[0].body, got[1].body)
				assert.Equal(t, got[0].path, got[1].path)
			}
			started, ended := got[0], got[len(got)-1]
			assert.Equal(t, started.path, ended.path, "TASK-2: one task")
			assert.True(t, strings.HasPrefix(started.path, hosting.BotsPath+"mira"+hosting.TasksSegment))
			assert.JSONEq(t, `{"summary":"from Ada","message":"m-ada"}`, started.body)
			assert.JSONEq(t, `{"summary":"from Ada","outcome":"done","links":[{"url":"https://work.test/1","title":"one"}],"message":"m-ada"}`, ended.body)

			member.TaskStarted("from Bo", "")
			require.Eventually(t, func() bool { return len(s.requests()) == want+1 }, 5*time.Second, time.Millisecond)
			assert.NotEqual(t, started.path, s.requests()[want].path, "TASK-1: a new identifier for each task")
		})
	}
}

// The end told while a retry was asked is told again, and only where no task is in hand.
func TestReports_TaskSettled_SendsTheLastTasksEndAgain(t *testing.T) {
	s := startStandIn(t)
	member := newTestReports(t, s.client(t, &fakeClock{at: time.Now()})).member("mira")
	member.TaskSettled()
	member.TaskStarted("from Ada", "")
	member.TaskSettled()
	member.TaskEnded(TaskDone, nil)
	require.Eventually(t, func() bool { return len(s.requests()) == 2 }, 5*time.Second, time.Millisecond)

	member.TaskSettled()

	require.Eventually(t, func() bool { return len(s.requests()) == 3 }, 5*time.Second, time.Millisecond)
	got := s.requests()
	assert.Equal(t, got[1].path, got[2].path)
	assert.JSONEq(t, got[1].body, got[2].body)
	member.TaskStarted("from Bo", "")
	member.TaskSettled()
	require.Eventually(t, func() bool { return len(s.requests()) == 4 }, 5*time.Second, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	assert.Len(t, s.requests(), 4, "nothing is told again while a task is in hand")
}

func TestReports_SendsAnItemOfTheTaskInHandAndNoMoreItemsAfterA404(t *testing.T) {
	s := startStandIn(t)
	s.answer = func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, hosting.ItemsSegment) && len(s.requests()) > 2 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	member := newTestReports(t, s.client(t, &fakeClock{at: time.Now()})).member("mira")
	member.Item("i-early", "Subagent Explore", "", nil)
	member.TaskStarted("from Ada", "")
	member.Item("i-1", "Subagent Explore", "", nil)
	require.Eventually(t, func() bool { return len(s.requests()) == 2 }, 5*time.Second, time.Millisecond)
	task, item := s.requests()[0], s.requests()[1]
	assert.Equal(t, task.path+hosting.ItemsSegment+itemID(path.Base(task.path), "i-1"), item.path, "ITEM-1: an item of the task in hand; none before it")
	assert.JSONEq(t, `{"summary":"Subagent Explore"}`, item.body)

	member.Item("i-1", "Subagent Explore", TaskDone, []string{"Grep"})
	require.Eventually(t, func() bool { return len(s.requests()) == 3 }, 5*time.Second, time.Millisecond)
	member.Item("i-2", "Subagent Explore", "", nil)
	member.TaskEnded(TaskDone, nil)

	require.Eventually(t, func() bool { return len(s.requests()) == 4 }, 5*time.Second, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	got := s.requests()
	require.Len(t, got, 4, "ITEM-3: no item is sent after a 404")
	assert.Equal(t, task.path, got[3].path, "the task's end is still sent")
}

func TestReports_SendsTheUsageOfTheTaskInHandInItsOrderAndNoMoreAfterA404(t *testing.T) {
	s := startStandIn(t)
	hold := make(chan struct{})
	var unknown atomic.Bool
	s.answer = func(w http.ResponseWriter, r *http.Request) {
		if len(s.requests()) == 1 {
			<-hold
		}
		if unknown.Load() && strings.HasSuffix(r.URL.Path, hosting.UsageSuffix) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	member := newTestReports(t, s.client(t, &fakeClock{at: time.Now()})).member("mira")
	said := func(percent float64) agent.Usage {
		return agent.Usage{Limits: []agent.UsageLimit{{Window: agent.UsageWeek, Percent: &percent}}}
	}
	member.Usage(said(1))
	member.TaskStarted("from Ada", "")
	require.Eventually(t, func() bool { return len(s.requests()) == 1 }, 5*time.Second, time.Millisecond)
	five := 9.0
	member.Usage(agent.Usage{Limits: []agent.UsageLimit{{Window: agent.UsageFiveHour, Percent: &five}}})
	member.Usage(said(2))
	member.Usage(said(3))
	member.Usage(agent.Usage{Limits: []agent.UsageLimit{{Window: agent.UsageWeek}}})
	close(hold)
	require.Eventually(t, func() bool { return len(s.requests()) == 4 }, 5*time.Second, time.Millisecond)
	task, usage := s.requests()[0], s.requests()[2]
	assert.JSONEq(t, `{"limits":[{"window":"fiveHour","percent":9}]}`, s.requests()[1].body, "one of another limit is not left out")
	assert.Equal(t, task.path+hosting.UsageSuffix, usage.path, "USAGE-1: of the task in hand; none before it")
	assert.JSONEq(t, `{"limits":[{"window":"week","percent":3}]}`, usage.body, "USAGE-2: the latest of those queued")

	assert.JSONEq(t, `{"limits":[{"window":"week"}]}`, s.requests()[3].body, "one with no percent leaves the one before it")

	unknown.Store(true)
	member.Usage(said(4))
	require.Eventually(t, func() bool { return len(s.requests()) == 5 }, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool {
		member.mu.Lock()
		defer member.mu.Unlock()
		return member.noUsage
	}, 5*time.Second, time.Millisecond)
	member.Usage(said(5))
	member.TaskEnded(TaskDone, nil)

	require.Eventually(t, func() bool { return len(s.requests()) == 6 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, task.path, s.requests()[5].path, "no usage is sent after a 404, and the task's end is")
}

func TestReports_SendsABotsAvailabilityOnEachChangeAndAgainWithin30Seconds(t *testing.T) {
	s := startStandIn(t)
	waits, tick := make(chan time.Duration, 16), make(chan struct{})
	client := s.client(t, &fakeClock{at: time.Now()})
	client.sleep = func(ctx context.Context, d time.Duration) error {
		waits <- d
		select {
		case <-tick:
		case <-ctx.Done():
		}
		return ctx.Err()
	}
	member := newTestReports(t, client).member("mira")
	path := availabilityPath("mira")
	sent := func(n int) func() bool { return func() bool { return len(s.pathed(path)) == n } }

	member.available(Availability{Reason: AvailabilityStarting}, 1)
	require.Eventually(t, sent(1), 5*time.Second, time.Millisecond)
	assert.LessOrEqual(t, <-waits, hosting.ReportEvery)
	member.available(Availability{Reason: AvailabilityStarting}, 1)
	time.Sleep(20 * time.Millisecond)
	assert.Len(t, s.pathed(path), 1, "an unchanged availability is not sent at once")

	tick <- struct{}{}
	require.Eventually(t, sent(2), 5*time.Second, time.Millisecond)
	<-waits
	member.available(Availability{Available: true, Reason: "Available"}, 1)
	require.Eventually(t, sent(3), 5*time.Second, time.Millisecond)
	assert.Contains(t, s.pathed(path)[2].body, `"available":true`)

	<-waits
	member.unassigned()
	tick <- struct{}{}
	time.Sleep(20 * time.Millisecond)
	assert.Len(t, s.pathed(path), 3, "a bot no longer assigned is not reported")
}

func assignedBot(name, role string) json.RawMessage {
	return json.RawMessage(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"` + name +
		`","namespace":"game-team","generation":1},"spec":{"persona":{"role":"` + role +
		`"},"agent":{"harness":"claude-code"}}}`)
}

func TestAssign_RunsAPartForEachAssignedBotAndRestartsOnlyAChangedOne(t *testing.T) {
	s := startStandIn(t)
	reports := newTestReports(t, s.client(t, &fakeClock{at: time.Now()}))
	h := &host{options: Options{
		StatusFile: filepath.Join(t.TempDir(), "status.json"), HeartbeatInterval: 10 * time.Millisecond,
		Now: time.Now, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, slots: map[string]*slot{}, awaiting: true}
	// What makes the key of each part of mira, in the order the parts started.
	var keys []func() (*ecdsa.PrivateKey, error)
	h.prepare = func(part *service, bot *v1alpha1.Bot) {
		hostedPart(reports, func() bool { return false })(part, bot)
		if bot.Name == "mira" {
			keys = append(keys, part.newKey)
		}
	}
	h.failed = func(name string, generation int64, reason Reason, message string) {
		reports.member(name).report(unavailable(string(reason), generation, message, time.Now()))
	}
	t.Cleanup(h.stopAll)
	assign := func(bots ...hosting.AssignedBot) {
		h.assign(t.Context(), hosting.Assignment{Cursor: "c", Namespace: "game-team", Bots: bots}, reports)
	}
	slotOf := func(name string) *slot {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.slots[name]
	}
	mira := hosting.AssignedBot{Bot: assignedBot("mira", "Lead")}
	noor := hosting.AssignedBot{Bot: assignedBot("noor", "Artist")}

	assign(mira, noor)
	first := slotOf("mira")
	require.NotNil(t, first)
	require.NotNil(t, slotOf("noor"))

	var reordered map[string]any
	require.NoError(t, json.Unmarshal(mira.Bot, &reordered))
	rewritten, err := json.Marshal(reordered)
	require.NoError(t, err)
	woken := reports.member("mira").wake.next()
	assign(hosting.AssignedBot{Bot: rewritten, Drain: true, Wake: 1})
	assert.Same(t, first, slotOf("mira"), "ASSIGN-3: a change of drain and wake alone restarts no part")
	assert.True(t, closed(woken), "ASSIGN-4")
	assert.True(t, drainSet(reports.member("mira").drain), "DRAIN-1")
	assert.Nil(t, slotOf("noor"), "ASSIGN-3: a Bot that left")
	assign(mira)
	assert.False(t, drainSet(reports.member("mira").drain), "DRAIN-1: taken again")
	assert.Same(t, first, slotOf("mira"))
	assign(hosting.AssignedBot{Bot: mira.Bot, StopMessages: []string{"turn-1"}})
	assert.True(t, reports.member("mira").stops.has("turn-1"), "STEPS-4")
	assert.Same(t, first, slotOf("mira"), "STEPS-4: a change of the stops alone restarts no part")
	assign(mira)

	bound := mira
	bound.Binding = json.RawMessage(`{"controller":"game"}`)
	assign(bound)
	second := slotOf("mira")
	assert.NotSame(t, first, second, "ASSIGN-3: a changed binding")
	changed := bound
	changed.Bot = assignedBot("mira", "Director")
	assign(changed)
	assert.NotSame(t, second, slotOf("mira"), "ASSIGN-3: a changed bot")
	require.Len(t, keys, 3)
	original, err := keys[0]()
	require.NoError(t, err)
	restarted, err := keys[2]()
	require.NoError(t, err)
	assert.Same(t, original, restarted, "a part started again keeps its Bot's key, which the server pinned")

	assign(hosting.AssignedBot{Bot: json.RawMessage(strings.Replace(string(mira.Bot), "game-team", "other-team", 1))})
	assert.Equal(t, string(ReasonBotInvalid), slotOf("mira").State)
	require.Eventually(t, func() bool {
		got := s.pathed(availabilityPath("mira"))
		return len(got) > 0 && strings.Contains(got[len(got)-1].body, `"reason":"BotInvalid"`)
	}, 5*time.Second, time.Millisecond)
}

// before0442 is the assignment a PC's daemon of 0.1.4 and of 0.1.5 answered for a Bot of the packaged class.
const before0442 = `{"cursor":"e3b74b7dd4ab9b83af477a276dfc6321","namespace":"default","pc":true,"bots":[{"bot":` +
	`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira","namespace":"default","generation":1},` +
	`"spec":{"persona":{"role":"Lead"},"agent":{"harness":"claude-code"},` +
	`"workspaces":[{"name":"home","template":{"class":"standard","lifetime":"Bot"}}],"placement":"Shared"}}}]}`

func TestAssign_RunsTheBotOfAPCsDaemonThatStillNamesAClass(t *testing.T) {
	named := `"template":{"class":"standard",`
	for name, c := range map[string]struct {
		change func(a string) string
		runs   bool
	}{
		"as the daemon of before gives it": {change: func(a string) string { return a }, runs: true},
		"at a place that is no PC":         {change: func(a string) string { return strings.Replace(a, `"pc":true,`, "", 1) }},
		"with a class of the Bot itself": {change: func(a string) string {
			return strings.Replace(a, `"placement"`, `"class":"standard","placement"`, 1)
		}},
		"with another unknown field of the template": {change: func(a string) string {
			return strings.Replace(a, named, named+`"size":"big",`, 1)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			var given hosting.Assignment
			require.NoError(t, json.Unmarshal([]byte(c.change(before0442)), &given))
			reports := newTestReports(t, startStandIn(t).client(t, &fakeClock{at: time.Now()}))
			h := &host{options: Options{
				StatusFile: filepath.Join(t.TempDir(), "status.json"), HeartbeatInterval: 10 * time.Millisecond,
				Now: time.Now, Logger: slog.New(slog.DiscardHandler),
			}, slots: map[string]*slot{}, awaiting: true}
			var started []*v1alpha1.Bot
			h.prepare = func(_ *service, bot *v1alpha1.Bot) { started = append(started, bot) }
			var refused []Reason
			h.failed = func(_ string, _ int64, reason Reason, _ string) { refused = append(refused, reason) }
			t.Cleanup(h.stopAll)

			h.assign(t.Context(), given, reports)
			if !c.runs {
				assert.Empty(t, started)
				assert.Equal(t, []Reason{ReasonBotInvalid}, refused)
				return
			}
			require.Len(t, started, 1)
			assert.Equal(t, []v1alpha1.WorkspaceAttachment{{Name: "home", Template: &v1alpha1.WorkspaceTemplate{
				Lifetime: v1alpha1.LifetimeBot,
			}}}, started[0].Spec.Workspaces)

			first := h.slots["mira"]
			given.Bots[0].Bot = json.RawMessage(strings.Replace(string(given.Bots[0].Bot), named, `"template":{`, 1))
			h.assign(t.Context(), given, reports)
			assert.Same(t, first, h.slots["mira"], "the same Bot from a daemon that names no class restarts no part")
		})
	}
}

// outcomes are the messages and outcomes of the task reports sent for mira, one for each, as the tasks they
// are of are numbered from 1.
func (s *hostingStandIn) outcomes() []string {
	numbers := map[string]int{}
	var all []string
	for _, r := range s.requests() {
		if !strings.HasPrefix(r.path, hosting.BotsPath+"mira"+hosting.TasksSegment) {
			continue
		}
		if numbers[r.path] == 0 {
			numbers[r.path] = len(numbers) + 1
		}
		var task hosting.Task
		_ = json.Unmarshal([]byte(r.body), &task)
		all = append(all, fmt.Sprintf("%d %s %s", numbers[r.path], task.Message, task.Outcome))
	}

	return all
}

// sends asserts that the task reports sent for mira are want and no more.
func (s *hostingStandIn) sends(t *testing.T, want ...string) {
	t.Helper()
	assert.Eventually(t, func() bool { return len(s.outcomes()) >= len(want) }, 5*time.Second, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, want, s.outcomes())
}

func TestReports_AMessageTakenAgainGoesOnWithItsTask(t *testing.T) {
	s := startStandIn(t)
	member := newTestReports(t, s.client(t, &fakeClock{at: time.Now()})).member("mira")
	member.TaskStarted("hello", "first")
	member.TaskStarted("hello", "first")
	member.TaskStarted("hello", "second")
	member.TaskEnded(TaskDone, nil)
	member.TaskEnded(TaskDone, nil)
	member.TaskStarted("no message", "")
	member.TaskStarted("no message", "")
	member.unassigned()
	member.unassigned()
	s.sends(t, "1 first ", "1 first cancelled", "2 second ", "2 second done", "3  ", "3  cancelled", "4  ", "4  cancelled")
}

func TestAssign_ARestartedPartGoesOnWithTheTaskInHandUnlessItTakesNoMessage(t *testing.T) {
	mira := func(role string, drain bool, resume string) hosting.AssignedBot {
		return hosting.AssignedBot{Bot: assignedBot("mira", role), Drain: drain, Resume: resume}
	}
	unread := mira("Lead", false, "")
	unread.Bot = json.RawMessage(strings.Replace(string(unread.Bot), "game-team", "other-team", 1))
	for name, c := range map[string]struct {
		next  []hosting.AssignedBot
		drain drainState
		want  []string
	}{
		"it changed":                             {[]hosting.AssignedBot{mira("Director", false, "")}, drainState{}, []string{"1 first "}},
		"it changed as it stops after the task":  {[]hosting.AssignedBot{mira("Director", true, "first")}, drainState{set: true, resume: "first"}, []string{"1 first "}},
		"it changed as it stops after no task":   {[]hosting.AssignedBot{mira("Director", true, "")}, drainState{set: true}, []string{"1 first ", "1 first cancelled"}},
		"it only stops, and its part goes on":    {[]hosting.AssignedBot{mira("Lead", true, "")}, drainState{set: true}, []string{"1 first "}},
		"it changed to one that no part can run": {[]hosting.AssignedBot{unread}, drainState{}, []string{"1 first ", "1 first cancelled"}},
		"it left":                                {nil, drainState{}, []string{"1 first ", "1 first cancelled"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := startStandIn(t)
			reports := newTestReports(t, s.client(t, &fakeClock{at: time.Now()}))
			h := &host{options: Options{
				StatusFile: filepath.Join(t.TempDir(), "status.json"), HeartbeatInterval: 10 * time.Millisecond,
				Now: time.Now, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			}, slots: map[string]*slot{}, awaiting: true}
			h.prepare = hostedPart(reports, func() bool { return false })
			h.failed = func(string, int64, Reason, string) {}
			t.Cleanup(h.stopAll)
			h.assign(t.Context(), hosting.Assignment{Cursor: "c", Namespace: "game-team", Bots: []hosting.AssignedBot{mira("Lead", false, "")}}, reports)
			member := reports.member("mira")
			member.TaskStarted("hello", "first")

			h.assign(t.Context(), hosting.Assignment{Cursor: "d", Namespace: "game-team", Bots: c.next}, reports)
			s.sends(t, c.want...)
			got := member.drain.state()
			got.changed, got.late = nil, nil
			assert.Equal(t, c.drain, got)
		})
	}
}

func TestHostedPart_GivesAPartItsNameThePCFactAndTheBotsReportsAndDrain(t *testing.T) {
	reports := newTestReports(t, startStandIn(t).client(t, &fakeClock{}))
	for _, pc := range []bool{true, false} {
		part := &service{}
		hostedPart(reports, func() bool { return pc })(part, &v1alpha1.Bot{ObjectMeta: metav1.ObjectMeta{Name: "mira"}})
		assert.Equal(t, "mira", part.botHeader)
		assert.Equal(t, pc, part.userLogin, "PLACE-1")
		require.NotNil(t, part.options.TaskHooks)
		tasks, drain := part.options.TaskHooks(BotRef{})
		assert.Same(t, reports.member("mira"), tasks)
		assert.Same(t, reports.member("mira").drain, drain)
		assert.NotNil(t, part.available)
	}
}

func TestHostsRequestsNameTheirBot(t *testing.T) {
	for _, name := range []string{"mira", ""} {
		s := startStandIn(t)
		s.answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }
		key, err := NewKey()
		require.NoError(t, err)
		token, err := NewTokenSource(s.server.URL, s.trust, s.credentialFile, key, time.Now, nil)
		require.NoError(t, err)
		token.bot = name
		space, err := NewWorkspace(WorkspaceConfig{
			URL: s.server.URL, TrustFile: s.trust, CredentialFile: s.credentialFile, Attachment: "work", Key: key, Bot: name,
		})
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		var running sync.WaitGroup
		running.Add(2)
		go func() { defer running.Done(); token.Run(ctx, func(error) {}) }()
		go func() { defer running.Done(); space.Run(ctx, func(error) {}) }()
		both := func() bool {
			var tokens, spaces bool
			for _, r := range s.requests() {
				tokens = tokens || r.path == tokenPath
				spaces = spaces || strings.HasPrefix(r.path, access.WorkspacesPath)
			}
			return tokens && spaces
		}
		require.Eventually(t, both, 5*time.Second, time.Millisecond)
		cancel()
		running.Wait()
		for _, r := range s.requests() {
			header := bottoken.HeaderBot
			if r.path != tokenPath {
				header = access.HeaderBot
			}
			assert.Equal(t, name, r.header.Get(header), r.path)
		}
	}
}

func drainSet(d *Drain) bool {
	return !d.takesNew()
}

func TestMessageEnvironments_ReadsTheMessagesEnvironmentAndNoneFromAServerBefore040(t *testing.T) {
	s := startStandIn(t)
	reports := newTestReports(t, s.client(t, &fakeClock{}))
	part := &service{}
	hostedPart(reports, func() bool { return false })(part, &v1alpha1.Bot{ObjectMeta: metav1.ObjectMeta{Name: "mira"}})
	require.NotNil(t, part.options.Environments)
	source := part.options.Environments(BotRef{})
	path := hosting.BotsPath + "mira" + hosting.MessagesSegment + "task-1" + hosting.EnvironmentSuffix
	answer := func(status int, body string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.answer = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}

	answer(http.StatusOK, `{"environment":{"API_KEY":"granted-value"}}`)
	env, err := source.Environment(t.Context(), "task-1")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"API_KEY": "granted-value"}, env)
	got := s.pathed(path)
	require.Len(t, got, 1, "the call is the message's own of its bot (ENV-1)")
	assert.Equal(t, http.MethodGet, got[0].method)

	answer(http.StatusNotFound, `{"error":"not_found"}`)
	env, err = source.Environment(t.Context(), "task-1")
	require.NoError(t, err, "a server before 0.4.0 answers 404, which is no environment (ENV-3)")
	assert.Empty(t, env)

	answer(http.StatusConflict, `{"error":"message_done"}`)
	_, err = source.Environment(t.Context(), "task-1")
	assert.ErrorIs(t, err, ErrMessageDone, "a message the place ended is given to no adapter (ENV-4)")

	answer(http.StatusServiceUnavailable, `{"error":"internal"}`)
	_, err = source.Environment(t.Context(), "task-1")
	assert.Error(t, err, "a 5xx gives no task (ENV-3)")

	answer(http.StatusOK, `{"environment":{"API-KEY":"granted-value"}}`)
	_, err = source.Environment(t.Context(), "task-1")
	require.Error(t, err, "an answer breaking interface 2's ENV-1 is none")
	assert.NotContains(t, err.Error(), "granted-value")
}

func TestMessageFiles_AsksTheServerToPutTheMessagesFilesAndReadsWhereTheyAre(t *testing.T) {
	s := startStandIn(t)
	reports := newTestReports(t, s.client(t, &fakeClock{}))
	part := &service{}
	hostedPart(reports, func() bool { return false })(part, &v1alpha1.Bot{ObjectMeta: metav1.ObjectMeta{Name: "mira"}})
	require.NotNil(t, part.options.Files)
	source := part.options.Files(BotRef{})
	path := hosting.BotsPath + "mira" + hosting.MessagesSegment + "task-1" + hosting.FilesSuffix
	answer := func(status int, body string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.answer = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}

	answer(http.StatusOK, `{"files":[{"name":"notes.txt","type":"text/plain","size":5,"path":"/workspace/attachments/task-1/notes.txt"}]}`)
	files, err := source.Files(t.Context(), "task-1")
	require.NoError(t, err)
	assert.Equal(t, []hosting.MessageFile{{Name: "notes.txt", Type: "text/plain", Size: 5, Path: "/workspace/attachments/task-1/notes.txt"}}, files)
	got := s.pathed(path)
	require.Len(t, got, 1, "the call is the message's own of its bot (FILES-1)")
	assert.Equal(t, http.MethodPut, got[0].method)

	answer(http.StatusNotFound, `{"error":"not_found"}`)
	files, err = source.Files(t.Context(), "task-1")
	require.NoError(t, err, "a server before 0.5.0 answers 404, which is no file (FILES-3)")
	assert.Empty(t, files)

	answer(http.StatusConflict, `{"error":"no_home"}`)
	_, err = source.Files(t.Context(), "task-1")
	assert.ErrorIs(t, err, ErrNoHome)

	answer(http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`)
	_, err = source.Files(t.Context(), "task-1")
	require.Error(t, err, "a 5xx gives no task (FILES-3)")
	assert.NotErrorIs(t, err, ErrNoHome)

	for label, body := range map[string]string{
		"a path of another message": `{"files":[{"name":"a","size":1,"path":"/workspace/attachments/other/a"}]}`,
		"a name with a separator":   `{"files":[{"name":"../a","size":1,"path":"/workspace/attachments/task-1/../a"}]}`,
		"a name with a newline":     `{"files":[{"name":"a\nb","size":1,"path":"/workspace/attachments/task-1/a\nb"}]}`,
	} {
		answer(http.StatusOK, body)
		_, err = source.Files(t.Context(), "task-1")
		assert.Error(t, err, label)
	}
}

func closed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}
