package screen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What one turn read of a page is void for the next one that drives the target.
func TestRunning_AnotherTurnHasNoneOfTheRefs(t *testing.T) {
	r := newRunning(nil)
	require.NoError(t, r.drive(Turn{UID: "a", Task: "1"}))
	r.current, r.refs["tab"] = "tab", map[string]int64{"e1": 1}

	require.NoError(t, r.drive(Turn{UID: "a", Task: "1"}))
	assert.NotEmpty(t, r.refs, "control")
	require.NoError(t, r.drive(Turn{UID: "b", Task: "2"}))
	assert.Empty(t, r.refs)
	assert.Empty(t, r.current)
}

func TestRunning_TheSameBotsNextTurnKeepsItsTab(t *testing.T) {
	r := newRunning(nil)
	require.NoError(t, r.drive(Turn{UID: "a", Task: "1"}))
	r.current = "tab"
	require.NoError(t, r.drive(Turn{UID: "a", Task: "2"}))
	assert.Equal(t, "tab", r.current)
}

// A call does not go on, unnamed, in the tab another Bot's turn left.
func TestRunning_AnotherBotNamesItsTab(t *testing.T) {
	m := NewManager(&source{target: newFake()}, allow)
	page := newFake()
	page.opened = []string{"https://allowed.test/"}
	r := newRunning(page)
	require.NoError(t, r.drive(Turn{UID: "a", Task: "1"}))
	r.current = "t1"
	require.NoError(t, r.drive(Turn{UID: "b", Task: "2"}))

	_, err := m.tab(t.Context(), r, "")
	require.ErrorContains(t, err, CodeTargetRequired)
	got, err := m.tab(t.Context(), r, "t1")
	require.NoError(t, err)
	assert.Equal(t, "t1", got)
	got, err = m.tab(t.Context(), r, "")
	require.NoError(t, err)
	assert.Equal(t, "t1", got)
}

// A call that was picked for one turn does not begin once another has come to drive the target.
func TestManager_ACallDoesNotBeginUnderAnotherTurn(t *testing.T) {
	m := NewManager(&source{target: newFake()}, allow)
	r := newRunning(newFake())
	require.NoError(t, r.drive(Turn{UID: "b", Task: "2"}))

	_, _, ok := m.begin(t.Context(), r, "browser", Turn{UID: "a", Task: "1"})
	assert.False(t, ok)
	call, _, ok := m.begin(t.Context(), r, "browser", Turn{UID: "b", Task: "2"})
	require.True(t, ok, "control")
	m.end(r, call)
}

// refusing is a target that no other turn may drive.
type refusing struct{ *fake }

func (refusing) DrivenBy(Turn) error { return errors.New("it cannot follow") }

// sharedSource is a source whose targets one turn holds, that keeps whether the hold a call took was given up.
type sharedSource struct {
	source
	givenUp bool
}

func (s *sharedSource) Take(context.Context, bool) (Turn, func(), bool) {
	return Turn{UID: "a", Task: "1"}, func() { s.givenUp = true }, true
}

func (s *sharedSource) Over(Turn) bool { return false }

// A turn that takes the targets for a call that then reaches none of them does not keep them.
func TestManager_AHoldOfACallThatReachesNothingIsGivenUp(t *testing.T) {
	src := &sharedSource{}
	m := NewManager(src, allow)
	m.running["browser"] = newRunning(refusing{newFake()})

	_, _, err := m.pick(t.Context(), "browser")

	require.ErrorContains(t, err, "cannot follow")
	assert.True(t, src.givenUp)
}

// The Manager that adopts a target knows whose turn read its pages.
func TestAdopt_KnowsWhoseRefsItKeeps(t *testing.T) {
	first := NewManager(&source{target: newFake()}, allow)
	kept := &outliving{fake: newFake()}
	r := newRunning(kept)
	first.running["browser"] = r
	require.NoError(t, r.drive(Turn{UID: "a", Task: "1"}))
	r.current, r.refs["t1"] = "t1", map[string]int64{"e1": 1}
	first.keep(t.Context(), "browser", r)

	next := NewManager(&source{target: newFake()}, allow)
	require.NoError(t, next.Adopt(t.Context(), "browser", newFake(), kept.note.Load().(json.RawMessage)))
	adopted := next.running["browser"]
	require.NotEmpty(t, adopted.refs, "control")
	require.NoError(t, adopted.drive(Turn{UID: "b", Task: "2"}))

	assert.Empty(t, adopted.refs)
}

// The line of a call says which of the Bots that share the targets made it.
func TestManager_ACallsLineNamesItsBot(t *testing.T) {
	var log bytes.Buffer
	m := NewManager(&source{target: newFake()}, allow).Log(slog.New(slog.NewTextHandler(&log, nil)))
	server := httptest.NewServer(m.HandlerFor(Caller{Bot: "chat-of-ada", UID: "u"}))
	t.Cleanup(server.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"screen_targets","arguments":{}}}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	assert.Contains(t, log.String(), "bot=chat-of-ada")
}
