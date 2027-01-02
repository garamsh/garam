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

// A person who watches, or stops the Bot, is told of to nobody: their first input is what opens.
func TestManager_TellsATargetOnceAPersonPutsAnInputToIt(t *testing.T) {
	w := &handed{waiting: newWaiting()}
	w.opened = []string{"https://allowed.test/"}
	m := NewManager(&targetSource{target: w}, allow)
	ctx := t.Context()

	require.NoError(t, m.Hold(ctx, "browser"))
	_, err := m.Frame(ctx, "browser")
	require.NoError(t, err)
	_, held := w.told()
	require.False(t, held, "held and watched")
	require.NoError(t, m.Do(ctx, "browser", Input{Type: InputClick}))
	first, held := w.told()
	require.True(t, held)
	_, err = m.Frame(ctx, "browser")
	require.NoError(t, err)
	renewed, held := w.told()
	assert.Greater(t, renewed, first, "a frame renews it")
	assert.True(t, held)
	require.NoError(t, m.Release(ctx, "browser"))
	_, held = w.told()
	assert.False(t, held, "handed back")

	require.NoError(t, m.Hold(ctx, "browser"))
	_, err = m.Frame(ctx, "browser")
	require.NoError(t, err)
	_, held = w.told()
	assert.False(t, held, "an input of the hold before opens nothing")
	require.NoError(t, m.Release(ctx, "browser"))

	m.Lease(time.Millisecond)
	require.NoError(t, m.Hold(ctx, "browser"))
	require.NoError(t, m.Do(ctx, "browser", Input{Type: InputClick}))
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
	// drawn is what its tab shows now; where it is empty, the host of the address the tab is listed at.
	drawn []string
}

func (s *showing) Drawn(ctx context.Context, tab string) ([]string, error) {
	if s.drawn != nil {
		return s.drawn, nil
	}
	tabs, err := s.Tabs(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tabs {
		if t.ID == tab {
			return []string{hostname(t.URL)}, nil
		}
	}

	return nil, refuse(CodeTargetRequired, "no tab %q", tab)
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
	require.NoError(t, m.Adopt(t.Context(), "browser", w, []byte(`{"held":true,"opened":true}`)))
	_, held := w.told()
	assert.True(t, held)

	w = &handed{waiting: newWaiting()}
	m = NewManager(&targetSource{target: w}, allow)
	require.NoError(t, m.Adopt(t.Context(), "browser", w, []byte(`{"held":true}`)))
	_, held = w.told()
	assert.False(t, held, "held, with no input yet")
}

// An input while the Bot's call goes on waits for it, so that nothing of the call passes as the person's.
func TestManager_TellsNobodyHoldsItWhileTheBotsCallGoesOn(t *testing.T) {
	w := &handed{waiting: newWaiting()}
	w.opened = []string{"https://allowed.test/"}
	m := NewManager(&targetSource{target: w}, allow)
	r, _, release, err := m.pickLocked(t.Context(), "browser")
	require.NoError(t, err)
	require.NotNil(t, r)
	holding := make(chan error, 1)
	go func() { holding <- m.Hold(t.Context(), "browser") }()
	require.Eventually(t, func() bool { return m.isHeld("browser") }, time.Second, time.Millisecond)
	_, err = m.Frame(t.Context(), "browser")
	require.NoError(t, err)
	acting := make(chan error, 1)
	go func() { acting <- m.Do(t.Context(), "browser", Input{Type: InputClick}) }()

	assert.Never(t, func() bool { _, held := w.told(); return held }, 100*time.Millisecond, 5*time.Millisecond)
	release()
	require.NoError(t, <-holding)
	require.NoError(t, <-acting)
	_, held := w.told()
	assert.True(t, held)
}

// What is asked about is what the tab shows, its frames too, and not the address it is listed at; a tab that is
// not found is shown to nobody.
func TestManager_AsksAboutWhatATabShowsAndNotWhereItGoes(t *testing.T) {
	s := &showing{fake: newFake(), refused: "shown.test", drawn: []string{"allowed.test", "shown.test"}}
	cs := session(t, NewManager(&targetSource{target: s}, allow))
	_, isErr := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/page"})
	require.False(t, isErr)
	for _, tool := range []string{"screen_read", "screen_screenshot"} {
		text, isErr := call(t, cs, tool, map[string]any{"target": "browser"})
		assert.True(t, isErr, tool)
		assert.NotContains(t, text, "shown.test", "the refusal names no site")
	}

	s.drawn = nil
	_, isErr = call(t, cs, "screen_screenshot", map[string]any{"target": "browser", "tab": "gone"})
	assert.True(t, isErr, "a tab that is not found")
}

// moving is a target whose page goes on while it is read or shot.
type moving struct {
	*showing
	to []string
}

func (m *moving) Screenshot(context.Context, string) ([]byte, error) {
	m.drawn = m.to
	return []byte("png"), nil
}

func (m *moving) Read(context.Context, string) (Reading, error) {
	m.drawn = m.to
	return Reading{Host: "allowed.test", Nodes: m.nodes}, nil
}

// A page is asked about before it is read or shot and again after, so that neither the page it leaves nor the
// one it goes to passes.
func TestManager_AsksAboutAPageThatMovesBeforeAndAfter(t *testing.T) {
	for _, tool := range []string{"screen_read", "screen_screenshot"} {
		for name, way := range map[string][2]string{
			"leaves a refused page": {"refused.test", "allowed.test"},
			"goes to one":           {"allowed.test", "refused.test"},
		} {
			t.Run(tool+" "+name, func(t *testing.T) {
				s := &moving{showing: &showing{fake: newFake(), refused: "refused.test", drawn: []string{way[0]}}, to: []string{way[1]}}
				cs := session(t, NewManager(&targetSource{target: s}, allow))
				_, isErr := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
				require.False(t, isErr)

				_, isErr = call(t, cs, tool, map[string]any{"target": "browser"})

				assert.True(t, isErr)
			})
		}
	}
}
