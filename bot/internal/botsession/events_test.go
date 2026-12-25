package botsession_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/botsession"
)

func TestPage_AnswersTheWholeEventsOfAnAnswerThatWasCutOff(t *testing.T) {
	events := []agent.Event{
		{Seq: 4, Task: "t", Type: agent.EventToolCall, Call: &agent.ToolCall{ID: "c", Name: "Write", Input: json.RawMessage(`{"content":"` + strings.Repeat("x", 100) + `"}`)}},
		{Seq: 5, Task: "t", Type: agent.EventMessage, Text: "said"},
	}
	raw, err := json.Marshal(agent.EventPage{Events: events, Next: 9})
	require.NoError(t, err)

	got, next, err := botsession.Page(raw)
	require.NoError(t, err)
	assert.Equal(t, uint64(9), next)
	require.Len(t, got, 2)
	assert.Equal(t, "Write", got[0].Call.Name)
	assert.Empty(t, got[0].Call.Input, "what a tool was called with is left out")

	got, next, err = botsession.Page(raw[:len(raw)-20])
	require.NoError(t, err)
	assert.Equal(t, uint64(4), next, "it goes on after the last whole event")
	assert.Len(t, got, 1)

	_, _, err = botsession.Page(raw[:40])
	assert.Error(t, err, "no whole event")
	got, next, err = botsession.Page([]byte(`{"more":{"a":[1]},"events":null,"next":3}`))
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, uint64(3), next)
	_, _, err = botsession.Page([]byte("[]"))
	assert.Error(t, err)
}

// serve answers events reads with those after the number asked for, two at a time.
func serve(t *testing.T, events []agent.Event) botsession.Dial {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		if events == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		after, err := strconv.Atoi(r.URL.Query().Get("after"))
		assert.NoError(t, err)
		end := min(after+2, len(events))
		_ = json.NewEncoder(w).Encode(agent.EventPage{Events: events[after:end], Next: uint64(end)}) //nolint:gosec // a small number
	}))
	t.Cleanup(server.Close)

	return func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
}

func TestEnd_IsWhatTheLastTaskSaidThatItCalledAToolAndHowItEnded(t *testing.T) {
	first := []agent.Event{
		{Seq: 1, Task: "before", Type: agent.EventMessage, Text: "another"},
		{Seq: 2, Task: "before", Type: agent.EventTaskDone, Outcome: agent.OutcomeCompleted},
		{Seq: 3, Task: "last", Type: agent.EventMessage, Text: "one"},
		{Seq: 4, Task: "last", Type: agent.EventToolCall, Call: &agent.ToolCall{ID: "c", Name: "Agent", Agent: "Explore"}},
		{Seq: 5, Task: "last", Type: agent.EventMessage, Parent: "c", Text: "a subagent's"},
		{Seq: 6, Task: "last", Type: agent.EventToolResult, Result: &agent.ToolResult{ID: "c"}},
		{Seq: 7, Task: "last", Type: agent.EventMessage, Text: strings.Repeat("é", botsession.MaxSaid/2)},
	}
	for name, c := range map[string]struct {
		events []agent.Event
		want   []agent.EventType
	}{
		"no session":          {},
		"no task":             {events: []agent.Event{}},
		"the last runs still": {events: first},
		"the last ended": {
			events: append(first[:7:7], agent.Event{Seq: 8, Task: "last", Type: agent.EventTaskDone, Outcome: agent.OutcomeFailed, Reason: "why"}),
			want:   []agent.EventType{agent.EventMessage, agent.EventToolCall, agent.EventMessage, agent.EventTaskDone},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := botsession.End(t.Context(), serve(t, c.events), "token")
			require.NoError(t, err)
			var types []agent.EventType
			said := 0
			for _, e := range got {
				types = append(types, e.Type)
				said += len(e.Text)
				assert.Equal(t, "last", e.Task)
				assert.Nil(t, e.Call, "nothing of what a tool was called with")
				assert.Nil(t, e.Result)
			}
			require.Equal(t, c.want, types)
			if c.want == nil {
				return
			}
			assert.LessOrEqual(t, said, botsession.MaxSaid)
			assert.Greater(t, said, botsession.MaxSaid-4)
			assert.True(t, strings.HasSuffix(got[2].Text, "é"), "it is cut between two characters")
			assert.Equal(t, agent.OutcomeFailed, got[3].Outcome)
			assert.Equal(t, "why", got[3].Reason)
		})
	}
}

func TestLastEnd_LeavesNoTaskThatEndsUnseen(t *testing.T) {
	said := agent.Event{Seq: 1, Task: "last", Type: agent.EventMessage, Text: "said"}
	done := func(o agent.Outcome) agent.Event {
		return agent.Event{Seq: 2, Task: "last", Type: agent.EventTaskDone, Outcome: o}
	}
	for name, c := range map[string]struct {
		session agent.Session
		events  []agent.Event
		// stopped is how the task ends once it is stopped, empty for an adapter that refuses a stop.
		stopped agent.Outcome
		stops   int
		want    int
		fails   bool
	}{
		"it ended":                     {session: agent.Session{State: agent.SessionIdle}, events: []agent.Event{said, done(agent.OutcomeFailed)}, want: 2},
		"there was none":               {session: agent.Session{State: agent.SessionIdle}},
		"the stop cuts it short":       {session: agent.Session{State: agent.SessionWorking, Task: "last"}, events: []agent.Event{said}, stopped: agent.OutcomeStopped, stops: 1},
		"the stop fails it":            {session: agent.Session{State: agent.SessionWorking, Task: "last"}, events: []agent.Event{said}, stopped: agent.OutcomeFailed, stops: 1},
		"it was complete before":       {session: agent.Session{State: agent.SessionWorking, Task: "last"}, events: []agent.Event{said}, stopped: agent.OutcomeCompleted, stops: 1, want: 2},
		"the adapter refuses the stop": {session: agent.Session{State: agent.SessionWorking, Task: "last"}, events: []agent.Event{said}, stops: 1, fails: true},
		"the adapter names no task":    {session: agent.Session{State: agent.SessionUnknown}, events: []agent.Event{said}},
	} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			stops := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				switch {
				case strings.HasSuffix(r.URL.Path, "/tasks/last/stop"):
					stops++
					if c.stopped == "" {
						w.WriteHeader(http.StatusInternalServerError)
						return
					}
					c.events = append(c.events, done(c.stopped))
					w.WriteHeader(http.StatusAccepted)
				case strings.HasSuffix(r.URL.Path, "/events"):
					after, _ := strconv.Atoi(r.URL.Query().Get("after"))
					_ = json.NewEncoder(w).Encode(agent.EventPage{Events: c.events[after:], Next: uint64(len(c.events))})
				default:
					_ = json.NewEncoder(w).Encode(c.session)
				}
			}))
			t.Cleanup(server.Close)
			events, err := botsession.LastEnd(t.Context(), func(ctx context.Context) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}, "token")
			assert.Equal(t, c.fails, err != nil)
			assert.Len(t, events, c.want)
			assert.Equal(t, c.stops, stops)
		})
	}
}
