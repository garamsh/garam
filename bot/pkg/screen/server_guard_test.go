package screen

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// slow is a target whose Open waits for the test, and which counts the calls it holds at once.
type slow struct {
	*fake
	inflight, most atomic.Int32
	enter          chan struct{}
	proceed        chan struct{}
	shot           []byte
}

func (s *slow) Open(ctx context.Context, url string) (Tab, error) {
	n := s.inflight.Add(1)
	for {
		m := s.most.Load()
		if n <= m || s.most.CompareAndSwap(m, n) {
			break
		}
	}
	defer s.inflight.Add(-1)
	s.enter <- struct{}{}
	<-s.proceed

	return s.fake.Open(ctx, url)
}

func (s *slow) Screenshot(context.Context, string) ([]byte, error) { return s.shot, nil }

type slowSource struct{ target Target }

func (s slowSource) Targets(context.Context) []Info {
	return []Info{{Kind: "browser", Hosts: []string{"allowed.test"}}}
}
func (s slowSource) Start(context.Context, Info) (Target, error) { return s.target, nil }

// TestScreen_ATargetTakesOneCallAtATime holds that two calls at one target do not overlap: the second
// waits for the first to end, and the target never holds two.
func TestScreen_ATargetTakesOneCallAtATime(t *testing.T) {
	target := &slow{fake: newFake(), enter: make(chan struct{}, 2), proceed: make(chan struct{})}
	m := NewManager(slowSource{target}, allow)
	cs := session(t, m)

	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
		}()
	}
	<-target.enter
	select {
	case <-target.enter:
		t.Fatal("a second call ran at the target while the first was in hand")
	case <-time.After(300 * time.Millisecond):
	}
	target.proceed <- struct{}{}
	<-target.enter
	target.proceed <- struct{}{}
	wg.Wait()

	assert.EqualValues(t, 1, target.most.Load())
	assert.Len(t, target.opened, 2)
}

type confirming struct {
	slowSource
	confirmed atomic.Bool
	started   atomic.Int32
}

func (c *confirming) Confirmed(context.Context) bool { return c.confirmed.Load() }
func (c *confirming) Start(ctx context.Context, i Info) (Target, error) {
	c.started.Add(1)
	return c.slowSource.Start(ctx, i)
}

// TestScreen_ATaskTheOwnerHasNotConfirmedIsRefusedAndStartsNothing holds that a Source that holds a
// task unconfirmed has every call refused not-confirmed with no target started, and that the same
// calls work once it is confirmed.
func TestScreen_ATaskTheOwnerHasNotConfirmedIsRefusedAndStartsNothing(t *testing.T) {
	src := &confirming{slowSource: slowSource{newFake()}}
	cs := session(t, NewManager(src, allow))

	t0 := map[string]any{"target": "browser"}
	for tool, args := range map[string]map[string]any{
		"screen_open":       {"target": "browser", "url": "https://allowed.test/"},
		"browser_tabs":      t0,
		"screen_read":       t0,
		"screen_screenshot": t0,
		"screen_click":      {"target": "browser", "ref": "e1"},
		"screen_type":       {"target": "browser", "ref": "e1", "text": "x"},
		"screen_scroll":     {"target": "browser", "dy": 5},
		"browser_navigate":  {"target": "browser", "url": "https://allowed.test/"},
	} {
		text, isErr := call(t, cs, tool, args)
		assert.True(t, isErr, tool)
		assert.Contains(t, text, CodeNotConfirmed, tool)
	}
	assert.Zero(t, src.started.Load(), "an unconfirmed task starts no browser")

	src.confirmed.Store(true)
	text, isErr := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	assert.False(t, isErr, text)
	assert.EqualValues(t, 1, src.started.Load())
}

// TestScreen_ANameAndAValueAreBoundedAndAScreenshotIsRefusedPastItsLimit holds the sizes a page does
// not choose.
func TestScreen_ANameAndAValueAreBoundedAndAScreenshotIsRefusedPastItsLimit(t *testing.T) {
	f := newFake()
	long := strings.Repeat("가", MaxText) // three bytes each
	f.nodes = []Node{{Element: Element{Role: "textbox", Name: long, Value: long}, Handle: 1}}
	target := &slow{fake: f, enter: make(chan struct{}, 4), proceed: make(chan struct{})}
	close(target.proceed)
	target.shot = make([]byte, MaxScreenshot+1)
	cs := session(t, NewManager(slowSource{target}, allow))

	call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	text, isErr := call(t, cs, "screen_read", map[string]any{"target": "browser"})
	require.False(t, isErr, text)
	got := Read{Elements: elementsOf(t, text)}
	require.Len(t, got.Elements, 1)
	assert.LessOrEqual(t, len(got.Elements[0].Name), MaxText)
	assert.LessOrEqual(t, len(got.Elements[0].Value), MaxText)
	assert.True(t, strings.HasPrefix(long, got.Elements[0].Name), "cut at a character's end")
	assert.Positive(t, len(got.Elements[0].Name))

	text, isErr = call(t, cs, "screen_screenshot", map[string]any{"target": "browser"})
	assert.True(t, isErr)
	assert.Contains(t, text, "larger than")
	target.shot = make([]byte, MaxScreenshot)
	_, isErr = call(t, cs, "screen_screenshot", map[string]any{"target": "browser"})
	assert.False(t, isErr, "a screenshot at the limit is answered")
}

// TestScreen_AClickWithNeitherARefNorAPointIsInvalidAndHalfAPointToo holds the refusal's name.
func TestScreen_AClickWithNeitherARefNorAPointIsInvalidAndHalfAPointToo(t *testing.T) {
	cs := session(t, NewManager(&source{target: newFake()}, allow))
	call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})

	for _, args := range []map[string]any{{"target": "browser"}, {"target": "browser", "x": 3.0}} {
		text, isErr := call(t, cs, "screen_click", args)
		assert.True(t, isErr)
		assert.Contains(t, text, CodeInvalidArgument)
	}
}

// TestScreen_HostsAreComparedWithoutRegardToCase holds that an address and a list agree where they
// differ in case alone.
func TestScreen_HostsAreComparedWithoutRegardToCase(t *testing.T) {
	require.NoError(t, checkSite("https://News.Example/a", []string{"news.example"}))
	require.NoError(t, checkSite("https://news.example/a", []string{"News.Example"}))
	require.Error(t, checkSite("https://news.example.evil/a", []string{"news.example"}))
}

// TestScreen_TheLogHoldsTheCallAndNotTheTextTyped holds that a call is logged by its tool and target,
// and that neither the text typed nor an address's query reaches the log.
func TestScreen_TheLogHoldsTheCallAndNotTheTextTyped(t *testing.T) {
	var buf bytes.Buffer
	f := newFake()
	m := NewManager(&source{target: f}, allow).Log(slog.New(slog.NewTextHandler(&buf, nil)))
	cs := session(t, m)
	call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/?token=hunter2-url"})
	call(t, cs, "screen_read", map[string]any{"target": "browser"})

	text, isErr := call(t, cs, "screen_type", map[string]any{"target": "browser", "ref": "e2", "text": "correct-horse-battery"})

	require.False(t, isErr, text)
	assert.Equal(t, []string{"correct-horse-battery"}, f.typed)
	logged := buf.String()
	assert.Contains(t, logged, "screen_type")
	assert.NotContains(t, logged, "correct-horse-battery")
	assert.NotContains(t, logged, "hunter2-url")
}
