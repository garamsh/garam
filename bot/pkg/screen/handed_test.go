package screen

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// handed is a target that keeps whom it was told holds it.
type handed struct {
	*waiting
	mu    sync.Mutex
	until []time.Time
}

func (h *handed) HandedTo(until time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.until = append(h.until, until)

	return nil
}

func (h *handed) told() (n int, held bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.until), len(h.until) > 0 && !h.until[len(h.until)-1].IsZero()
}

func TestManager_TellsATargetWhileAPersonHoldsIt(t *testing.T) {
	w := &handed{waiting: newWaiting()}
	w.opened = []string{"https://allowed.test/"}
	m := NewManager(&targetSource{target: w}, allow)
	ctx := t.Context()

	require.NoError(t, m.Hold(ctx, "browser"))
	first, held := w.told()
	require.True(t, held)
	_, err := m.Frame(ctx, "browser")
	require.NoError(t, err)
	renewed, held := w.told()
	assert.Greater(t, renewed, first, "a frame renews it")
	assert.True(t, held)
	require.NoError(t, m.Release(ctx, "browser"))
	_, held = w.told()
	assert.False(t, held, "handed back")

	m.Lease(time.Millisecond)
	require.NoError(t, m.Hold(ctx, "browser"))
	time.Sleep(5 * time.Millisecond)
	m.Sweep(ctx)
	_, held = w.told()
	assert.False(t, held, "lapsed")
}

// showing is a target that refuses to show the hosts it is told to, and keeps what it was asked.
type showing struct {
	*fake
	refused string
	mu      sync.Mutex
	asked   []string
}

func (s *showing) Shows(host string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, host)
	if host == s.refused {
		return errors.New("not to this task")
	}

	return nil
}

func (s *showing) Read(context.Context, string) (Reading, error) {
	return Reading{Host: "moved.test", Nodes: s.nodes}, nil
}

func TestManager_ShowsTheBotNoPageTheTargetRefuses(t *testing.T) {
	for _, refused := range []string{"allowed.test", "moved.test"} {
		t.Run(refused, func(t *testing.T) {
			s := &showing{fake: newFake(), refused: refused}
			cs := session(t, NewManager(&targetSource{target: s}, allow))
			_, isErr := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/page"})
			require.False(t, isErr)

			text, isErr := call(t, cs, "screen_read", map[string]any{"target": "browser"})
			assert.True(t, isErr)
			assert.Contains(t, text, CodeSiteRefused+":")
			assert.NotContains(t, text, "Hello")

			_, isErr = call(t, cs, "screen_screenshot", map[string]any{"target": "browser"})
			assert.Equal(t, refused == "allowed.test", isErr, "the tab's own page")

			text, isErr = call(t, cs, "browser_tabs", map[string]any{"target": "browser"})
			require.False(t, isErr, text)
			if refused == "allowed.test" {
				assert.NotContains(t, text, "allowed.test/page")
			} else {
				assert.Contains(t, text, "allowed.test/page")
			}
		})
	}
}

func TestManager_TellsAnAdoptedTargetThatAPersonStillHoldsIt(t *testing.T) {
	w := &handed{waiting: newWaiting()}
	m := NewManager(&targetSource{target: w}, allow)
	require.NoError(t, m.Adopt(t.Context(), "browser", w, []byte(`{"held":true}`)))
	_, held := w.told()
	assert.True(t, held)
}
