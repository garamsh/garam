package screen

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// waiting is a target whose navigation lasts until its call is cancelled, as a page that does not load does,
// and whose screenshots are counted and sized as a test says.
type waiting struct {
	*fake
	started     chan struct{}
	shots       atomic.Int32
	shotSize    int
	navigations atomic.Int32
}

func (w *waiting) Navigate(ctx context.Context, _, _ string) error {
	w.navigations.Add(1)
	select {
	case w.started <- struct{}{}:
	default:
	}
	<-ctx.Done()

	return ctx.Err()
}

func (w *waiting) Screenshot(context.Context, string) ([]byte, error) {
	w.shots.Add(1)
	if w.shotSize > 0 {
		return make([]byte, w.shotSize), nil
	}

	return []byte("png"), nil
}

// targetSource is a source of the one target it is given, whatever its kind.
type targetSource struct{ target Target }

func (s *targetSource) Targets(context.Context) []Info {
	return []Info{{Kind: "browser", Hosts: []string{"allowed.test"}}}
}

func (s *targetSource) Start(context.Context, Info) (Target, error) { return s.target, nil }

func newWaiting() *waiting { return &waiting{fake: newFake(), started: make(chan struct{}, 1)} }

// TestScreen_ATakeOverCancelsTheCallInHandAtOnce holds that the person's take over does not wait for the Bot's
// navigation to end: the call in hand is cancelled, the Bot is told the target was taken over, and the take over
// is made.
func TestScreen_ATakeOverCancelsTheCallInHandAtOnce(t *testing.T) {
	w := newWaiting()
	m := NewManager(&targetSource{target: w}, allow)
	cs := session(t, m)
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	answered := make(chan string, 1)
	go func() {
		text, _ := call(t, cs, "browser_navigate", map[string]any{"target": "browser", "url": "https://allowed.test/slow"})
		answered <- text
	}()
	select {
	case <-w.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the navigation did not begin")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	require.NoError(t, m.Hold(ctx, "browser"), "the take over waits for no navigation")

	select {
	case text := <-answered:
		assert.True(t, strings.HasPrefix(text, CodeTakenOver+":"), "the Bot's call answered %q", text)
	case <-time.After(5 * time.Second):
		t.Fatal("the Bot's call in hand was not ended by the take over")
	}
	text, isErr := call(t, cs, "browser_navigate", map[string]any{"target": "browser", "url": "https://allowed.test/again"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeTakenOver+":"), text)
	assert.EqualValues(t, 1, w.navigations.Load(), "no call reaches the target while it is held")
}

// TestScreen_TheTakeOverOfATargetThatRunsNothingServesTheBotAfterTheHandBack holds that a target a take over
// started has a call slot of its own: the Bot's call after the hand back is served and not left waiting.
func TestScreen_TheTakeOverOfATargetThatRunsNothingServesTheBotAfterTheHandBack(t *testing.T) {
	m := NewManager(&source{target: newFake()}, allow)
	cs := session(t, m)
	require.NoError(t, m.Hold(t.Context(), "browser"))
	require.NoError(t, m.Release(t.Context(), "browser"))

	done := make(chan struct{})
	go func() {
		defer close(done)
		text, isErr := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
		assert.False(t, isErr, text)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the Bot's call waits for a slot the take over left taken")
	}
}

// TestScreen_AStoppedTargetIsStoppedForThePersonToo holds that the organization's decision is put to the person's
// take over, input and frame as to the Bot's calls, and that a refused take over starts no browser.
func TestScreen_AStoppedTargetIsStoppedForThePersonToo(t *testing.T) {
	var permitted atomic.Bool
	permitted.Store(true)
	src := &source{target: newFake()}
	m := NewManager(src, func(context.Context, string) bool { return permitted.Load() })
	cs := session(t, m)
	ctx := t.Context()
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.NoError(t, m.Hold(ctx, "browser"))
	_, err := m.Frame(ctx, "browser")
	require.NoError(t, err, "control: a target the decision allows gives its frame")

	permitted.Store(false)

	_, err = m.Frame(ctx, "browser")
	assert.ErrorIs(t, err, ErrStopped)
	assert.ErrorIs(t, m.Do(ctx, "browser", Input{Type: InputClick}), ErrStopped)
	assert.ErrorIs(t, m.Hold(ctx, "browser"), ErrStopped)
	assert.ErrorIs(t, m.Clear(ctx, "browser", nil), ErrStopped)

	idle := &source{target: newFake()}
	refused := NewManager(idle, func(context.Context, string) bool { return false })
	assert.ErrorIs(t, refused.Hold(ctx, "browser"), ErrStopped)
	assert.Zero(t, idle.started.Load(), "a refused take over starts no browser")
}

// TestScreen_ATakeOverEndsWithItsClientWhereNothingRenewsIt holds that a take over is a lease: the Bot has the
// target again once the lease ran out, and the person's frames and input keep it.
func TestScreen_ATakeOverEndsWithItsClientWhereNothingRenewsIt(t *testing.T) {
	lease := 400 * time.Millisecond
	m := NewManager(&source{target: newFake()}, allow).Lease(lease)
	cs := session(t, m)
	ctx := t.Context()
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.NoError(t, m.Hold(ctx, "browser"))

	for range 4 { // the watch and the input keep it past its lease
		time.Sleep(lease / 2)
		_, err := m.Frame(ctx, "browser")
		require.NoError(t, err)
		require.NoError(t, m.Do(ctx, "browser", Input{Type: InputScroll, DY: 1}))
	}
	text, isErr := call(t, cs, "screen_targets", map[string]any{})
	require.False(t, isErr, text)
	assert.True(t, m.States(ctx)[0].Held, "renewed, it is still the person's")
	text, isErr = call(t, cs, "screen_read", map[string]any{"target": "browser"})
	assert.True(t, strings.HasPrefix(text, CodeTakenOver+":"), "renewed, the Bot is refused: %q", text)

	time.Sleep(2 * lease) // the client is gone
	assert.False(t, m.States(ctx)[0].Held)
	text, isErr = call(t, cs, "screen_read", map[string]any{"target": "browser"})
	assert.False(t, isErr, "the Bot has the target again: %s", text)
	assert.ErrorIs(t, m.Do(ctx, "browser", Input{Type: InputScroll}), ErrNotHeld)
}

// TestScreen_AFrameIsMadeOnceInAWhileAndNeverPastTheLimit holds that a person who asks for frames faster than
// FrameEvery is given the last, and a frame past MaxScreenshot is refused.
func TestScreen_AFrameIsMadeOnceInAWhileAndNeverPastTheLimit(t *testing.T) {
	w := newWaiting()
	m := NewManager(&targetSource{target: w}, allow)
	cs := session(t, m)
	ctx := t.Context()
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.NoError(t, m.Hold(ctx, "browser"))

	for range 5 {
		png, err := m.Frame(ctx, "browser")
		require.NoError(t, err)
		assert.Equal(t, []byte("png"), png)
	}
	assert.EqualValues(t, 1, w.shots.Load(), "five asks in a moment make one frame")
	time.Sleep(FrameEvery + 50*time.Millisecond)
	_, err := m.Frame(ctx, "browser")
	require.NoError(t, err)
	assert.EqualValues(t, 2, w.shots.Load())

	big := newWaiting()
	big.shotSize = MaxScreenshot + 1
	bm := NewManager(&targetSource{target: big}, allow)
	bcs := session(t, bm)
	_, _ = call(t, bcs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.NoError(t, bm.Hold(ctx, "browser"))
	_, err = bm.Frame(ctx, "browser")
	assert.ErrorIs(t, err, ErrFrameTooLarge)
}

// slowClear is a source whose clearing of the profile lasts until it is let go.
type slowClear struct {
	targetSource
	entered chan struct{}
	proceed chan struct{}
	cleared atomic.Int32
}

func (s *slowClear) Clear(context.Context, Info) error {
	close(s.entered)
	<-s.proceed
	s.cleared.Add(1)

	return nil
}

// TestScreen_ClearChecksAndEmptiesAsOneStep holds that no call of the Bot starts a browser between the check that
// the Bot holds no task and the emptying of its profile, and that a check that refuses leaves the profile and the
// browser as they were.
func TestScreen_ClearChecksAndEmptiesAsOneStep(t *testing.T) {
	f := newFake()
	src := &slowClear{targetSource: targetSource{target: f}, entered: make(chan struct{}), proceed: make(chan struct{})}
	m := NewManager(src, allow)
	cs := session(t, m)
	ctx := t.Context()
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	busy := errors.New("busy")
	require.ErrorIs(t, m.Clear(ctx, "browser", func() error { return busy }), busy)
	assert.False(t, f.closed.Load(), "a refused clear leaves the browser")
	assert.Zero(t, src.cleared.Load())

	cleared := make(chan error, 1)
	go func() {
		cleared <- m.Clear(ctx, "browser", func() error {
			if m.mu.TryLock() {
				m.mu.Unlock()
				return errors.New("the check ran outside the lock the clearing is made under")
			}
			return nil
		})
	}()
	select {
	case <-src.entered:
	case err := <-cleared:
		t.Fatalf("the clear ended before it emptied the profile: %v", err)
	}
	opened := make(chan string, 1)
	go func() {
		text, _ := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/b"})
		opened <- text
	}()
	select {
	case <-opened:
		t.Fatal("the Bot's call was served while the profile was being emptied")
	case <-time.After(200 * time.Millisecond):
	}
	close(src.proceed)
	require.NoError(t, <-cleared)
	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("the Bot's call was not served after the clear")
	}
	assert.EqualValues(t, 1, src.cleared.Load())
}
