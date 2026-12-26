package bot_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/bot"
)

// scripted is a harness whose every task reports events and completes.
type scripted struct{ events []agent.Event }

func (s scripted) Info() agent.Info {
	return agent.Info{Harness: agentfake.Harness, SpecRelease: agent.SpecRelease}
}
func (s scripted) Check(agent.SessionSpec) error                        { return nil }
func (s scripted) Start(agent.SessionSpec) (agentserver.Session, error) { return s, nil }
func (s scripted) Forget(context.Context, string) error                 { return nil }
func (s scripted) Close()                                               {}

func (s scripted) Run(_ context.Context, _ agent.TaskRequest, emit func(agent.Event)) (agent.Outcome, string) {
	for _, e := range s.events {
		emit(e)
	}
	return agent.OutcomeCompleted, ""
}

// answering is a fakeMailbox that keeps what each message was answered.
type answering struct {
	*fakeMailbox

	mu    sync.Mutex
	saids map[string]string
}

func (a *answering) Answer(_ context.Context, m bot.Message, _ agent.Outcome, said string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.saids[m.ID] = said
	return nil
}

func (a *answering) said(id string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	said, ok := a.saids[id]
	return said, ok
}

// The driver reads at most 64 KiB of an answer: a task whose events are larger ends all the same, its
// answer whole, and the message after it is given.
func TestDriver_EndsATaskWhoseEventsAreLargerThanAnAnswerItReads(t *testing.T) {
	result := func(output string) agent.Event {
		return agent.Event{Type: agent.EventToolResult, Result: &agent.ToolResult{ID: "c", Output: output}}
	}
	long := strings.Repeat("a", 200<<10)
	input, err := json.Marshal(map[string]string{"file_path": "/data/a", "content": long})
	require.NoError(t, err)
	answer := strings.Repeat("긴 답의 한 줄 <&> \"q\"\n", 6000) + strings.Repeat("줄 없는 답", 8000)
	for name, events := range map[string][]agent.Event{
		"a large result":                  {result(long)},
		"a large Write input":             {{Type: agent.EventToolCall, Call: &agent.ToolCall{ID: "c", Name: "Write", Input: input, Subject: long}}},
		"a result full of <":              {result(strings.Repeat("<", 100<<10))},
		"a result of control characters":  {result(strings.Repeat("\x1b", 100<<10))},
		"two large results in one page":   {result(long[:30<<10]), result(long[:30<<10])},
		"Korean where the result is cut":  {result("a" + strings.Repeat("한", 60<<10))},
		"an update with a large input":    {{Type: agent.EventToolUpdate, Update: &agent.ToolUpdate{ID: "c", Input: input, Output: long}}},
		"a final answer longer than that": {{Type: agent.EventMessage, Text: answer}},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			server := agentserver.New(scripted{events: events}, agentserver.Config{
				Token: func() ([]byte, error) { return []byte(adapterToken), nil },
			})
			var mu sync.Mutex
			largest := 0
			p.mu.Lock()
			p.adapter = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				recorded := httptest.NewRecorder()
				server.ServeHTTP(recorded, r)
				if strings.HasSuffix(r.URL.Path, "/events") {
					mu.Lock()
					largest = max(largest, recorded.Body.Len())
					mu.Unlock()
				}
				w.WriteHeader(recorded.Code)
				_, _ = w.Write(recorded.Body.Bytes())
			})
			p.mu.Unlock()
			mailbox := &answering{fakeMailbox: newFakeMailbox(), saids: map[string]string{}}
			mailbox.order("001-large", "first")
			mailbox.order("002-next", "second")
			runDriverOn(t, p, driverBot(agentfake.Harness), mailbox, &sleeps{}, &logs{})

			require.Eventually(t, func() bool { _, ok := mailbox.said("002-next"); return ok }, 10*time.Second, time.Millisecond,
				"the message after the large one is never answered")
			said, _ := mailbox.said("001-large")
			if events[0].Type == agent.EventMessage {
				assert.Equal(t, answer, said, "the answer is not the whole of what was said")
			}
			mu.Lock()
			defer mu.Unlock()
			assert.LessOrEqual(t, largest, agent.MaxEventPage)
		})
	}
}

// A bot started anew between two pieces of a long message reads the session's events from the
// first, and answers the message as it was said.
func TestDriver_AnswersALongMessageWholeWhenStartedAnewBetweenItsPieces(t *testing.T) {
	p := startAdapter(t)
	answer := strings.Repeat("긴 답의 한 줄\n", 6000)
	server := agentserver.New(scripted{events: []agent.Event{{Type: agent.EventMessage, Text: answer}}}, agentserver.Config{
		Token: func() ([]byte, error) { return []byte(adapterToken), nil },
	})
	// Until the second process starts, a read past the first piece is held and never answered.
	var anew atomic.Bool
	held := make(chan struct{}, 1)
	p.mu.Lock()
	p.adapter = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !anew.Load() && strings.HasSuffix(r.URL.Path, "/events") && r.URL.Query().Get("after") != "0" {
			select {
			case held <- struct{}{}:
			default:
			}
			<-r.Context().Done()
			return
		}
		server.ServeHTTP(w, r)
	})
	p.mu.Unlock()
	start := func() (*answering, context.CancelFunc, <-chan struct{}) {
		mailbox := &answering{fakeMailbox: newFakeMailbox(), saids: map[string]string{}}
		mailbox.order("001-long", "first")
		driver, err := bot.NewDriver(bot.DriverConfig{
			Bot: driverBot(agentfake.Harness), Place: p, Messages: mailbox, Sleep: (&sleeps{}).sleep,
			Logger: slog.New(slog.DiscardHandler),
		})
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			driver.Run(ctx)
		}()
		return mailbox, cancel, done
	}

	first, cancel, done := start()
	select {
	case <-held:
	case <-time.After(10 * time.Second):
		t.Fatal("the message's first piece is never read past")
	}
	cancel()
	<-done
	_, answered := first.said("001-long")
	require.False(t, answered, "control: the first process has not the whole message")

	anew.Store(true)
	second, cancel, done := start()
	defer func() {
		cancel()
		<-done
	}()
	require.Eventually(t, func() bool { _, ok := second.said("001-long"); return ok }, 10*time.Second, time.Millisecond)
	said, _ := second.said("001-long")
	assert.Equal(t, answer, said)
}
