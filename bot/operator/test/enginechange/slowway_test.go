package enginechange_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/bot"
)

const adapterToken = "adapter-token-0123456789abcdef0123456789"

// slowPlace is a place whose way opens slow after it was first asked for, by a clock that goes on as the bot's
// process sleeps. It serves garam's chat and the engine's adapter too.
type slowPlace struct {
	t    *testing.T
	slow time.Duration

	mu    sync.Mutex
	now   time.Time
	asked time.Time
	// runs are the runs that began, and polls how often garam was polled while the way was waited for.
	runs    []string
	waiting bool
	polls   int
	garam   *garam
	chat    *httptest.Server
	adapter *httptest.Server
}

func newSlowPlace(t *testing.T, slow time.Duration) *slowPlace {
	t.Helper()
	p := &slowPlace{t: t, slow: slow, now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), garam: &garam{}}
	p.garam.turns = []*turn{{name: "turn-1", from: p.now, answers: map[string]bool{}}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /bots/{bot}/chat", p.poll)
	mux.HandleFunc("POST /bots/{bot}/chat/turns/{turn}/reply", p.reply)
	mux.HandleFunc("GET /bots/{bot}/chat/forgets", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	p.chat = httptest.NewTLSServer(mux)
	t.Cleanup(p.chat.Close)
	p.adapter = httptest.NewServer(agentfake.New(func() ([]byte, error) { return []byte(adapterToken), nil }))
	t.Cleanup(p.adapter.Close)

	return p
}

func (p *slowPlace) poll(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	if p.waiting {
		p.polls++
	}
	var done *turn
	if r.URL.Query().Get("cursor") != "" {
		done = p.garam.turns[0]
	}
	t := p.garam.poll(p.now, done)
	p.mu.Unlock()
	if t == nil {
		time.Sleep(5 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"cursor": t.run, "turn": map[string]any{
		"id": t.name, "sender": "grn:acme/iam/user/person-1", "body": "ping", "run": t.run,
	}})
}

func (p *slowPlace) reply(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.garam.turns[0].answered++
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"id": "reply-1", "sentAt": "2027-01-01T00:00:00Z"}`))
}

// sleep has the clock go on by d.
func (p *slowPlace) sleep(ctx context.Context, d time.Duration) error {
	p.mu.Lock()
	p.now = p.now.Add(d)
	p.mu.Unlock()
	time.Sleep(time.Millisecond)

	return ctx.Err()
}

func (p *slowPlace) BeginRun(_ context.Context, _, run string, _ bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.asked.IsZero() {
		p.asked = p.now
	}
	if p.waiting = p.now.Sub(p.asked) < p.slow; p.waiting {
		return errors.New("the way before is not answered yet")
	}
	p.runs = append(p.runs, run)

	return nil
}

func (p *slowPlace) EndRun(context.Context)              {}
func (p *slowPlace) RunOver() <-chan struct{}            { return nil }
func (p *slowPlace) Redialled()                          {}
func (p *slowPlace) Rewrite()                            {}
func (p *slowPlace) AdapterTokens() (string, string)     { return adapterToken, "" }
func (p *slowPlace) Services() []botv1.ServicePermission { return nil }
func (p *slowPlace) Session() (access.Workspace, bool) {
	return access.Workspace{
		Attachment: "main", Model: access.Model{BaseURL: "https://gateway.invalid/v1"},
		Tools: []access.Tool{{Name: "hub", URL: "https://tools.invalid/hub", Way: true}},
	}, true
}

func (p *slowPlace) Dial(ctx context.Context) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", p.adapter.Listener.Addr().String())
}

// Token, Proof, Refused and Obtained are the bot's identity at garam, which these tests do not look at.
func (p *slowPlace) Token() string                                { return "token" }
func (p *slowPlace) Proof(string, string, string) (string, error) { return "proof", nil }
func (p *slowPlace) Refused(string)                               {}
func (p *slowPlace) Obtained() <-chan struct{}                    { return nil }

// start runs the bot's process until the test, or what it answers, ends it.
func (p *slowPlace) start() (stop func()) {
	p.t.Helper()
	root := filepath.Join(p.t.TempDir(), "garam.crt")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.chat.Certificate().Raw})
	require.NoError(p.t, os.WriteFile(root, certificate, 0o600))
	controller, err := bot.NewControllerClient(bot.ControllerConfig{
		URL: p.chat.URL, Origin: "https://garam.invalid", RootFile: root, Address: "grn:acme/iam/bot/mira", Identity: p,
	})
	require.NoError(p.t, err)
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: &botv1.Bot{
			Name: mira, Namespace: namespace,
			Spec: botv1.BotSpec{Persona: botv1.Persona{Role: "helper"}, Agent: botv1.Agent{Harness: agentfake.Harness}},
		},
		Place: p, Messages: bot.NewChatSource(controller), Sleep: p.sleep,
	})
	require.NoError(p.t, err)
	ctx, cancel := context.WithCancel(p.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		driver.Run(ctx)
	}()
	stop = func() {
		cancel()
		<-done
	}
	p.t.Cleanup(stop)

	return stop
}

func (p *slowPlace) eventually(what string, holds func() bool) {
	p.t.Helper()
	require.Eventually(p.t, func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return holds()
	}, 20*time.Second, time.Millisecond, what)
}

// The word to drop a token is waited for 40 seconds at most, and garam gives a turn to one process for 30.
func TestProcess_KeepsItsTurnWhileItsWayTakesLongerThanGaramsThirtySeconds(t *testing.T) {
	p := newSlowPlace(t, 40*time.Second)
	p.start()

	p.eventually("the turn is answered", func() bool { return p.garam.turns[0].answered > 0 })

	p.mu.Lock()
	defer p.mu.Unlock()
	assert.Equal(t, []string{"turn-1/1"}, p.runs)
	assert.Zero(t, p.polls, "it asked for another turn while it held one")
	assert.Equal(t, 1, p.garam.turns[0].outs)
	assert.Equal(t, 1, p.garam.turns[0].answered)
}

func TestProcess_ThatDiesWhileItsWayOpensLeavesATurnThatEndsWithinItsThreeTimes(t *testing.T) {
	p := newSlowPlace(t, 40*time.Second)
	stop := p.start()
	p.eventually("garam's 30 seconds are over", func() bool { return !p.asked.IsZero() && p.now.Sub(p.asked) > lease })
	stop()
	p.start()

	p.eventually("the turn is answered", func() bool { return p.garam.turns[0].answered > 0 })

	p.mu.Lock()
	defer p.mu.Unlock()
	assert.Equal(t, []string{"turn-1/2"}, p.runs, "the run before had not begun")
	assert.Equal(t, 1, p.garam.turns[0].answered)
}
