package agentserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agentserver"
)

const conversation = "0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11"

// stepped is a harness whose runs and forgets each end when the test says, whatever their context.
type stepped struct {
	mu   sync.Mutex
	did  []string
	next chan struct{}
}

func (h *stepped) Info() v1alpha1.Info                                     { return v1alpha1.Info{} }
func (h *stepped) Check(v1alpha1.SessionSpec) error                        { return nil }
func (h *stepped) Close()                                                  {}
func (h *stepped) Start(v1alpha1.SessionSpec) (agentserver.Session, error) { return h, nil }

func (h *stepped) step(what string) {
	h.mu.Lock()
	h.did = append(h.did, what+" begins")
	h.mu.Unlock()
	<-h.next
	h.mu.Lock()
	h.did = append(h.did, what+" ends")
	h.mu.Unlock()
}

func (h *stepped) Run(_ context.Context, task v1alpha1.TaskRequest, _ func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	h.step(task.ID)

	return v1alpha1.OutcomeCompleted, ""
}

func (h *stepped) Forget(context.Context, string) error {
	h.step("forget")

	return nil
}

func TestServer_ForgetsAConversationBetweenTheRunsBesideIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &stepped{next: make(chan struct{})}
		server := agentserver.New(h, agentserver.Config{Token: func() ([]byte, error) { return []byte("token"), nil }})
		do := func(method, path string, body any) int {
			raw, err := json.Marshal(body)
			require.NoError(t, err)
			r := httptest.NewRequest(method, v1alpha1.PathPrefix+path, strings.NewReader(string(raw)))
			r.Header.Set("Authorization", "Bearer token")
			w := httptest.NewRecorder()
			server.ServeHTTP(w, r)

			return w.Code
		}
		task := func(id string) v1alpha1.TaskRequest {
			return v1alpha1.TaskRequest{ID: id, Conversation: conversation, Input: []v1alpha1.Input{{Text: "hello"}}}
		}
		spec := v1alpha1.SessionSpec{Bot: v1alpha1.Bot{Name: "mira"}, Home: &v1alpha1.Home{}, Model: v1alpha1.Model{UserLogin: true}}
		require.Equal(t, http.StatusCreated, do(http.MethodPut, "sessions/s", spec))

		require.Equal(t, http.StatusAccepted, do(http.MethodPost, "sessions/s/tasks", task("one")))
		synctest.Wait()
		// Stopped, the task is over for the caller while its run has not returned.
		require.Equal(t, http.StatusAccepted, do(http.MethodPost, "sessions/s/tasks/one/stop", nil))
		forgotten := make(chan int, 1)
		go func() { forgotten <- do(http.MethodPost, "sessions/s/conversations/"+conversation+"/forget", nil) }()
		synctest.Wait()
		require.Equal(t, http.StatusAccepted, do(http.MethodPost, "sessions/s/tasks", task("two")))
		for range 3 {
			synctest.Wait()
			h.next <- struct{}{}
		}
		synctest.Wait()

		assert.Equal(t, http.StatusNoContent, <-forgotten)
		assert.Equal(t, []string{"one begins", "one ends", "forget begins", "forget ends", "two begins", "two ends"}, h.did)
	})
}

// chatty is a harness whose one run reports events.
type chatty struct {
	stepped

	events []v1alpha1.Event
}

func (h *chatty) Start(v1alpha1.SessionSpec) (agentserver.Session, error) { return h, nil }

func (h *chatty) Run(_ context.Context, _ v1alpha1.TaskRequest, emit func(v1alpha1.Event)) (v1alpha1.Outcome, string) {
	for _, e := range h.events {
		emit(e)
	}

	return v1alpha1.OutcomeCompleted, ""
}

func TestServer_ForgetsTheOldestInputsAndOutputsPastWhatASessionKeeps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		output := strings.Repeat("a", 30<<10)
		input := json.RawMessage(`{"content":"` + strings.Repeat("b", 30<<10) + `"}`)
		h := &chatty{events: []v1alpha1.Event{
			{Type: v1alpha1.EventMessage, Text: "said"},
			{Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "c", Input: input}},
		}}
		for range 150 {
			h.events = append(h.events,
				v1alpha1.Event{Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{ID: "c", Output: output}},
				v1alpha1.Event{Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "c", Input: input}})
		}
		server := agentserver.New(h, agentserver.Config{Token: func() ([]byte, error) { return []byte("token"), nil }})
		do := func(method, path, body string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, v1alpha1.PathPrefix+path, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer token")
			w := httptest.NewRecorder()
			server.ServeHTTP(w, r)

			return w
		}
		require.Equal(t, http.StatusCreated, do(http.MethodPut, "sessions/s", `{"bot":{"name":"mira"},"model":{"userLogin":true}}`).Code)
		require.Equal(t, http.StatusAccepted, do(http.MethodPost, "sessions/s/tasks", `{"id":"one","input":[{"text":"hello"}]}`).Code)
		synctest.Wait()

		var events []v1alpha1.Event
		for after := uint64(0); ; {
			var page v1alpha1.EventPage
			require.NoError(t, json.Unmarshal(do(http.MethodGet, fmt.Sprintf("sessions/s/events?after=%d&wait=0", after), "").Body.Bytes(), &page))
			if len(page.Events) == 0 {
				break
			}
			events = append(events, page.Events...)
			after = page.Next
		}

		require.Len(t, events, 303, "every event stays")
		kept := 0
		for i, e := range events {
			require.Equal(t, uint64(i)+1, e.Seq)
			if e.Call != nil {
				kept += len(e.Call.Input)
			}
			if e.Result != nil {
				kept += len(e.Result.Output)
			}
		}
		assert.LessOrEqual(t, kept, 8<<20)
		assert.Equal(t, "said", events[0].Text, "a message's words are forgotten")
		assert.Empty(t, events[1].Call.Input)
		assert.Equal(t, len(input), events[1].Call.InputBytes)
		assert.Empty(t, events[2].Result.Output)
		assert.Equal(t, &v1alpha1.Cut{Bytes: len(output)}, events[2].Result.OutputCut)
		assert.Equal(t, output, events[300].Result.Output, "the newest output is not the one forgotten")
		assert.JSONEq(t, string(input), string(events[301].Call.Input), "the newest input is not the one forgotten")
	})
}
