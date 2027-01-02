package daemon_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// slow holds each call until the test lets it go, or its context ends.
type slow struct {
	came chan string
	let  chan struct{}
}

func (s *slow) Holds(context.Context, string) (bool, error) { return true, nil }

func (s *slow) Guide(context.Context, string, string) (string, error) { return "", nil }

func (s *slow) Call(ctx context.Context, _, _, name string, _ json.RawMessage) (hubtool.Answer, error) {
	s.came <- name
	select {
	case <-s.let:
		return hubtool.Answer{Text: "done"}, nil
	case <-ctx.Done():
		return hubtool.Answer{}, ctx.Err()
	}
}

// slowHub is a hub whose bot ada waits for the answer of one call, and
// a way to make another.
func slowHub(t *testing.T) (*hub, *slow, func(name string) chan reference.ToolResult) {
	t.Helper()
	h := placeHub(t, "ada")
	s := &slow{came: make(chan string, 4), let: make(chan struct{}, 4)}
	h.errands = s
	h.run(t, 0)
	h.ask(t, "ada", "hello")
	require.Eventually(t, func() bool { _, ok := h.list(t, "ada"); return ok }, 5*time.Second, 10*time.Millisecond)
	return h, s, func(name string) chan reference.ToolResult {
		answered := make(chan reference.ToolResult, 1)
		go func() {
			result, err := h.api.CallTool(context.WithoutCancel(t.Context()), "ada", bottool.Entry, name, json.RawMessage(`{}`))
			assert.NoError(t, err)
			answered <- result
		}()
		return answered
	}
}

func TestHandOver_FinishesTheCallsInHandAndTakesNoMore(t *testing.T) {
	h, s, call := slowHub(t)
	first := call("list_documents")
	<-s.came
	over := make(chan error, 1)
	go func() { over <- h.tools.HandOver(t.Context(), time.Minute) }()
	select {
	case <-over:
		t.Fatal("a call is still in hand")
	case <-time.After(300 * time.Millisecond):
	}

	s.let <- struct{}{}
	require.NoError(t, <-over)
	assert.False(t, (<-first).Result.IsError)

	second := call("list_connectors")
	select {
	case <-s.came:
		t.Fatal("it is for the app that follows")
	case <-time.After(300 * time.Millisecond):
	}
	h.tools.TakeBack()
	assert.Equal(t, "list_connectors", <-s.came, "no app followed")
	s.let <- struct{}{}
	assert.False(t, (<-second).Result.IsError)
}

func TestHandOver_CutsACallThatTakesTooLong(t *testing.T) {
	h, s, call := slowHub(t)
	first := call("list_documents")
	<-s.came

	require.NoError(t, h.tools.HandOver(t.Context(), 50*time.Millisecond))

	cut := (<-first).Result
	require.NotNil(t, cut)
	assert.True(t, cut.IsError)
	assert.Contains(t, text(t, *cut), "make it again")

	h.tools.TakeBack()
	second := call("list_documents")
	<-s.came
	s.let <- struct{}{}
	assert.False(t, (<-second).Result.IsError, "a later call is not cut")
}
