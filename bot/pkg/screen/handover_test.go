package screen

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// outliving is a target that keeps a note and runs on.
type outliving struct {
	*fake
	note     atomic.Value
	outdated atomic.Bool
	left     atomic.Bool
}

func (o *outliving) Keep(note json.RawMessage) error { o.note.Store(note); return nil }
func (o *outliving) Leave()                          { o.left.Store(true) }
func (o *outliving) Outdated() bool                  { return o.outdated.Load() }

func (o *outliving) kept() json.RawMessage {
	note, _ := o.note.Load().(json.RawMessage)
	return note
}

// grantingSource is a source whose Bot has the task in hand, confirmed where it is granted.
type grantingSource struct {
	targetSource
	task    atomic.Value
	granted atomic.Value
}

func newGrantingSource(target Target, task, granted string) *grantingSource {
	s := &grantingSource{targetSource: targetSource{target: target}}
	s.task.Store(task)
	s.granted.Store(granted)

	return s
}

func (s *grantingSource) Confirmed(context.Context) bool {
	return s.task.Load() != "" && s.task.Load() == s.granted.Load()
}

func (s *grantingSource) Granted(ctx context.Context) string {
	if !s.Confirmed(ctx) {
		return ""
	}
	return s.task.Load().(string)
}
func (s *grantingSource) Grant(task string)         { s.granted.Store(task) }
func (s *grantingSource) Idle(context.Context) bool { return s.task.Load() == "" }

func TestAdopt_TheBotAndThePersonGoOnWhereTheyWere(t *testing.T) {
	target := &outliving{fake: newFake()}
	before := NewManager(newGrantingSource(target, "one", "one"), allow)
	cs := session(t, before)
	for _, url := range []string{"https://allowed.test/1", "https://allowed.test/2"} {
		text, isErr := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": url})
		require.False(t, isErr, text)
	}
	text, isErr := call(t, cs, "screen_read", map[string]any{"target": "browser", "tab": "t1"})
	require.False(t, isErr, text)
	before.Leave()
	assert.True(t, target.left.Load())
	assert.False(t, target.closed.Load())

	src := newGrantingSource(target, "one", "")
	m := NewManager(src, allow)
	require.NoError(t, m.Adopt(t.Context(), "browser", target, target.kept()))
	require.Error(t, m.Adopt(t.Context(), "browser", target, target.kept()), "there is one already")
	cs = session(t, m)
	text, isErr = call(t, cs, "screen_click", map[string]any{"target": "browser", "ref": "e2"})
	require.False(t, isErr, text)
	assert.Equal(t, []int64{12}, target.clicked, "the element that was read before, in the tab used last")

	require.NoError(t, m.Hold(t.Context(), "browser"))
	third := NewManager(newGrantingSource(target, "one", ""), allow)
	require.NoError(t, third.Adopt(t.Context(), "browser", target, target.kept()))
	text, isErr = call(t, session(t, third), "browser_tabs", map[string]any{"target": "browser"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeTakenOver), text)
	require.NoError(t, third.Release(t.Context(), "browser"))
	fourth := NewManager(newGrantingSource(target, "one", ""), allow)
	require.NoError(t, fourth.Adopt(t.Context(), "browser", target, target.kept()))
	cs = session(t, fourth)
	text, isErr = call(t, cs, "browser_tabs", map[string]any{"target": "browser"})
	assert.False(t, isErr, text)
	text, _ = call(t, cs, "screen_click", map[string]any{"target": "browser", "ref": "e2"})
	assert.True(t, strings.HasPrefix(text, CodeStaleRef), text)
	assert.EqualValues(t, "one", src.granted.Load())
}

func TestAdopt_ConfirmsNoOtherTask(t *testing.T) {
	target := &outliving{fake: newFake()}
	m := NewManager(newGrantingSource(target, "two", ""), allow)
	require.NoError(t, m.Adopt(t.Context(), "browser", target, json.RawMessage(`{"task":"one"}`)))
	text, isErr := call(t, session(t, m), "browser_tabs", map[string]any{"target": "browser"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeNotConfirmed), text)
}

func TestAdopt_RefusesATargetThatIsForbidden(t *testing.T) {
	target := &outliving{fake: newFake()}
	m := NewManager(&targetSource{target: target}, func(context.Context, string) bool { return false })
	assert.ErrorIs(t, m.Adopt(t.Context(), "browser", target, nil), ErrStopped)
}

func TestNote_IsKeptOfAConfirmationAndOfAHoldThatRanOut(t *testing.T) {
	target := &outliving{fake: newFake()}
	src := newGrantingSource(target, "one", "")
	m := NewManager(src, allow).Lease(time.Millisecond)
	require.NoError(t, m.Hold(t.Context(), "browser"))
	src.Grant("one")
	m.Note(t.Context())
	assert.Contains(t, string(target.kept()), `"task":"one"`)
	time.Sleep(2 * time.Millisecond)
	m.Sweep(t.Context())
	assert.NotContains(t, string(target.kept()), "held")
}

func TestSweep_ClosesAnOutdatedTargetThatNobodyIsAt(t *testing.T) {
	target := &outliving{fake: newFake()}
	src := newGrantingSource(target, "one", "one")
	m := NewManager(src, allow)
	text, isErr := call(t, session(t, m), "browser_tabs", map[string]any{"target": "browser"})
	require.False(t, isErr, text)
	swept := func() bool {
		m.Sweep(t.Context())
		return target.closed.Load()
	}
	target.outdated.Store(true)
	assert.False(t, swept(), "its Bot has a task in hand")
	src.task.Store("")
	require.NoError(t, m.Hold(t.Context(), "browser"))
	assert.False(t, swept(), "a person holds it")
	require.NoError(t, m.Release(t.Context(), "browser"))
	target.outdated.Store(false)
	assert.False(t, swept())
	target.outdated.Store(true)
	assert.True(t, swept())
}

func TestLeave_ClosesATargetThatCannotRunOn(t *testing.T) {
	f := newFake()
	m := NewManager(&targetSource{target: f}, allow)
	require.NoError(t, m.Hold(t.Context(), "browser"))
	m.Leave()
	assert.True(t, f.closed.Load())
}
