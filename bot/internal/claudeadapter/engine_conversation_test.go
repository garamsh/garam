package claudeadapter_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
	"github.com/garamsh/garam/bot/internal/claudeadapter/claudetest"
)

// TestEngine_GoesOnWithAConversation holds the Claude Code GARAM_BOT_CLAUDE names to what bot ADR
// 0141 counts on, against a stand-in of its provider: a turn after the adapter's process ended is told
// what was said before by the engine itself, the start of its request is the one the turn before sent,
// so that the provider's cache can answer for it, and a conversation the engine summed up goes on.
func TestEngine_GoesOnWithAConversation(t *testing.T) {
	command := os.Getenv("GARAM_BOT_CLAUDE")
	if command == "" {
		t.Skip("GARAM_BOT_CLAUDE names the Claude Code to run; `make test-login-engine` installs it")
	}
	var mu sync.Mutex
	var requests []string
	var full, hold atomic.Bool
	held := make(chan struct{}, 1)
	gateway := &claudetest.Gateway{
		Answer: func(body []byte) []map[string]any {
			mu.Lock()
			defer mu.Unlock()
			requests = append(requests, string(body))
			return []map[string]any{{"type": "text", "text": "<summary>a summary: the word is plum</summary>"}}
		},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if full.CompareAndSwap(true, false) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"prompt is too long: 210000 tokens > 200000 maximum"}}`))
			return
		}
		if hold.CompareAndSwap(true, false) {
			_, _ = io.Copy(io.Discard, r.Body)
			held <- struct{}{}
			<-r.Context().Done()
			return
		}
		gateway.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	root, files := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(files, "model"), []byte("model-key"), 0o600))
	turn := func(task, conversation, input string) (began bool, asked []string) {
		adapter := httptest.NewServer(claudeadapter.New(claudeadapter.Config{
			Command: command, DefaultDir: root, StateDir: t.TempDir(),
			Token: func() ([]byte, error) { return []byte("adapter-token"), nil },
		}))
		defer adapter.Close()
		r := &rig{t: t, url: adapter.URL, token: "adapter-token", spec: v1alpha1.SessionSpec{
			Bot:   v1alpha1.Bot{Name: "bot"},
			Home:  &v1alpha1.Home{Soul: "I am Mira."},
			Model: v1alpha1.Model{BaseURL: server.URL, KeyFile: filepath.Join(files, "model"), Name: "claude-haiku-4-5"},
		}}
		r.start("s")
		mu.Lock()
		requests = nil
		mu.Unlock()
		request := v1alpha1.TaskRequest{
			ID: task, Conversation: conversation, Earlier: "earlier: remembered-" + task, Input: []v1alpha1.Input{{Text: input}},
		}
		if hold.Load() {
			status, body := r.do(http.MethodPost, "sessions/s/tasks", request)
			require.Equal(t, http.StatusAccepted, status, string(body))
			<-held
			status, _ = r.do(http.MethodPost, "sessions/s/tasks/"+task+"/stop", nil)
			require.Equal(t, http.StatusAccepted, status)
			events := r.ended("s", task)
			require.Equal(t, v1alpha1.OutcomeStopped, done(t, events).Outcome, "%+v", events)
			return started(events), nil
		}
		events := r.runWith("s", request)
		require.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome, "%+v", events)
		r.do(http.MethodDelete, "sessions/s", nil)
		mu.Lock()
		defer mu.Unlock()
		require.NotEmpty(t, requests)
		for i, body := range requests {
			t.Logf("%s: request %d of %d bytes, %d of them the words", task, i, len(body), len(words(t, body)))
		}

		return started(events), append([]string(nil), requests...)
	}

	began, first := turn("one", oneChat, "the word is plum")
	assert.True(t, began)
	assert.Contains(t, first[len(first)-1], "remembered-one")

	began, second := turn("two", oneChat, "which word")
	assert.False(t, began)
	last := second[len(second)-1]
	assert.Contains(t, last, "the word is plum")
	assert.NotContains(t, last, "remembered-two")
	assertSameStart(t, first[len(first)-1], last)

	_, third := turn("three", oneChat, "the third thing")
	assertSameStart(t, last, third[len(third)-1])

	hold.Store(true)
	began, _ = turn("stopped", oneChat, "a long answer")
	assert.False(t, began)
	began, after := turn("after", oneChat, "which word")
	assert.False(t, began, "a turn stopped while it was answered ends no conversation")
	assert.Contains(t, after[len(after)-1], "the word is plum")
	assertSameStart(t, third[len(third)-1], after[len(after)-1])

	began, other := turn("four", otherChat, "which word")
	assert.True(t, began)
	assert.NotContains(t, strings.Join(other, ""), "the word is plum")

	turn("five", oneChat, "a long one")
	full.Store(true)
	began, six := turn("six", oneChat, "after the model's context was full")
	assert.False(t, began)
	assert.Greater(t, len(six), 1, "the engine asked for a summary first")
	began, seven := turn("seven", oneChat, "which word")
	assert.False(t, began, "a conversation summed up goes on")
	assert.Contains(t, seven[len(seven)-1], "<summary>a summary: the word is plum</summary>")
	assert.NotContains(t, seven[len(seven)-1], "the third thing", "what was summed up is not sent again")
}

func words(t *testing.T, body string) string {
	t.Helper()
	var request struct {
		Messages json.RawMessage `json:"messages"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &request))

	return string(request.Messages)
}

// assertSameStart asserts that next sends all of what before did, tools and system prompt first, and
// adds to its end. A cache mark moves with the end and is no part of what the cache compares.
func assertSameStart(t *testing.T, before, next string) {
	t.Helper()
	parts := func(body string) []string {
		var request struct {
			Model    string            `json:"model"`
			Tools    []json.RawMessage `json:"tools"`
			System   []json.RawMessage `json:"system"`
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &request))
		out := []string{request.Model}
		for _, tool := range request.Tools {
			out = append(out, unmarked(t, tool))
		}
		for _, block := range request.System {
			out = append(out, unmarked(t, block))
		}
		for _, m := range request.Messages {
			var blocks []json.RawMessage
			if json.Unmarshal(m.Content, &blocks) != nil {
				var text string
				require.NoError(t, json.Unmarshal(m.Content, &text))
				one, err := json.Marshal(map[string]string{"type": "text", "text": text})
				require.NoError(t, err)
				blocks = []json.RawMessage{one}
			}
			for _, block := range blocks {
				out = append(out, m.Role+unmarked(t, block))
			}
		}

		return out
	}
	was, is := parts(before), parts(next)
	require.GreaterOrEqual(t, len(is), len(was))
	for i := range was {
		if !assert.Equal(t, was[i], is[i], "part %d of %d", i, len(was)) {
			return
		}
	}
}

func unmarked(t *testing.T, block json.RawMessage) string {
	t.Helper()
	var fields map[string]any
	require.NoError(t, json.Unmarshal(block, &fields))
	delete(fields, "cache_control")
	out, err := json.Marshal(fields)
	require.NoError(t, err)

	return string(out)
}
