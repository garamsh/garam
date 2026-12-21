package screen

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fake is a target of canned pages that keeps what it was asked.
type fake struct {
	mu      sync.Mutex
	opened  []string
	clicked []int64
	typed   []string
	closed  atomic.Bool
	nodes   []Node
	over    bool
}

func (f *fake) Tabs(context.Context) ([]Tab, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tabs := []Tab{}
	for i, u := range f.opened {
		tabs = append(tabs, Tab{ID: "t" + string(rune('1'+i)), URL: u})
	}

	return tabs, nil
}

func (f *fake) Open(_ context.Context, url string) (Tab, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, url)

	return Tab{ID: "t" + string(rune('0'+len(f.opened))), URL: url}, nil
}

func (f *fake) Navigate(context.Context, string, string) error { return nil }

func (f *fake) Read(context.Context, string) (Reading, error) {
	return Reading{Host: "allowed.test", Nodes: f.nodes, Truncated: f.over}, nil
}

func (f *fake) Screenshot(context.Context, string) ([]byte, error) { return []byte("png"), nil }

func (f *fake) Click(_ context.Context, _ string, h int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clicked = append(f.clicked, h)

	return nil
}

func (f *fake) ClickAt(context.Context, string, float64, float64) (int64, error) { return 7, nil }

func (f *fake) Type(_ context.Context, _ string, _ int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.typed = append(f.typed, text)

	return nil
}

func (f *fake) Insert(_ context.Context, _ string, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.typed = append(f.typed, "insert:"+text)

	return nil
}

func (f *fake) Scroll(context.Context, string, float64, float64) error { return nil }
func (f *fake) Close() error                                           { f.closed.Store(true); return nil }

type source struct {
	target  *fake
	started atomic.Int32
}

func (s *source) Targets(context.Context) []Info {
	return []Info{{Kind: "browser", Hosts: []string{"allowed.test"}}}
}

func (s *source) Start(context.Context, Info) (Target, error) {
	s.started.Add(1)
	return s.target, nil
}

// session is a client of a Manager's server.
func session(t *testing.T, m *Manager) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	a, b := mcp.NewInMemoryTransports()
	_, err := m.Server().Connect(ctx, a, nil)
	require.NoError(t, err)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, b, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err)
	var text strings.Builder
	for _, c := range res.Content {
		if c, ok := c.(*mcp.TextContent); ok {
			text.WriteString(c.Text)
		}
	}

	return text.String(), res.IsError
}

func allow(context.Context, string) bool { return true }

func newFake() *fake {
	return &fake{nodes: []Node{
		{Element: Element{Role: "heading", Name: "Hello", Depth: 0}, Handle: 11},
		{Element: Element{Role: "button", Name: "Go", Depth: 1}, Handle: 12},
	}}
}

// TestScreen_ListsTheNineToolsOfVersionOne holds that the server offers exactly the tools of the first edition.
func TestScreen_ListsTheNineToolsOfVersionOne(t *testing.T) {
	cs := session(t, NewManager(&source{target: newFake()}, allow))
	got, err := cs.ListTools(context.Background(), nil)
	require.NoError(t, err)
	names := []string{}
	for _, tool := range got.Tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{
		"screen_targets", "screen_open", "screen_read", "screen_screenshot", "screen_click", "screen_type",
		"screen_scroll", "browser_tabs", "browser_navigate",
	}, names)
}

// TestScreen_AnOmittedTargetIsRefused holds that no tool but screen_targets works a target it was not told of, and
// that an omitted target never starts one.
func TestScreen_AnOmittedTargetIsRefused(t *testing.T) {
	src := &source{target: newFake()}
	cs := session(t, NewManager(src, allow))
	for tool, args := range map[string]map[string]any{
		"screen_open":       {"url": "https://allowed.test/"},
		"screen_read":       {},
		"screen_screenshot": {},
		"screen_click":      {"ref": "e1"},
		"screen_type":       {"ref": "e1", "text": "x"},
		"screen_scroll":     {"dy": 10},
		"browser_tabs":      {},
		"browser_navigate":  {"url": "https://allowed.test/"},
	} {
		text, isErr := call(t, cs, tool, args)
		assert.True(t, isErr, tool)
		assert.True(t, strings.HasPrefix(text, CodeTargetRequired+":"), "%s answered %q", tool, text)
	}
	text, isErr := call(t, cs, "screen_read", map[string]any{"target": "phone"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeTargetRequired+":"), text)
	assert.Zero(t, src.started.Load(), "a refused call starts nothing")
}

// TestScreen_RefusesEachSchemeButHTTPAtOpenAndNavigation holds one refusal for each scheme the browser target does not open,
// at screen_open and at browser_navigate, and that none reaches the target.
func TestScreen_RefusesEachSchemeButHTTPAtOpenAndNavigation(t *testing.T) {
	for name, address := range map[string]string{
		"file":       "file:///etc/passwd",
		"chrome":     "chrome://settings",
		"javascript": "javascript:alert(1)",
		"data":       "data:text/html,<p>x</p>",
		"about":      "about:config",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			cs := session(t, NewManager(&source{target: f}, allow))
			text, isErr := call(t, cs, "screen_open", map[string]any{"target": "browser", "url": address})
			assert.True(t, isErr)
			assert.True(t, strings.HasPrefix(text, CodeSiteRefused+":"), text)
			_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
			text, isErr = call(t, cs, "browser_navigate", map[string]any{"target": "browser", "url": address})
			assert.True(t, isErr)
			assert.True(t, strings.HasPrefix(text, CodeSiteRefused+":"), text)
			assert.Equal(t, []string{"https://allowed.test/"}, f.opened, "only the http address was opened")
		})
	}
}

// TestScreen_ChecksTheAddressItself holds the rule on its own: http and https and about:blank pass, and an address with no
// host, an IP literal off the list or no scheme does not.
func TestScreen_ChecksTheAddressItself(t *testing.T) {
	for _, ok := range []string{"http://allowed.test/", "https://allowed.test/a?b=c", "HTTPS://allowed.test/", blank} {
		assert.NoError(t, checkSite(ok, []string{"allowed.test"}), ok)
	}
	for _, bad := range []string{"", "allowed.test", "https:///x", "http://127.0.0.1/", "http://[::1]/", "ftp://allowed.test/", "https://other.test/", "about:blank#x", "about:"} {
		err := checkSite(bad, []string{"allowed.test"})
		var e *Error
		require.ErrorAs(t, err, &e, bad)
		assert.Equal(t, CodeSiteRefused, e.Code, bad)
	}
}

// TestScreen_AReadAnswersARefForOneReadOnly holds that a ref names an element until the next screen_read, which makes it stale.
func TestScreen_AReadAnswersARefForOneReadOnly(t *testing.T) {
	f := newFake()
	cs := session(t, NewManager(&source{target: f}, allow))
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	text, isErr := call(t, cs, "screen_read", map[string]any{"target": "browser"})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"host":"allowed.test"`)
	assert.Contains(t, text, `"ref":"e2"`)
	assert.Contains(t, text, `"truncated":false`)

	text, isErr = call(t, cs, "screen_click", map[string]any{"target": "browser", "ref": "e2"})
	require.False(t, isErr, text)
	assert.Equal(t, []int64{12}, f.clicked)

	_, _ = call(t, cs, "screen_read", map[string]any{"target": "browser"})
	f.nodes = f.nodes[:1] // the page changed: e2 is not of this answer
	_, _ = call(t, cs, "screen_read", map[string]any{"target": "browser"})
	text, isErr = call(t, cs, "screen_click", map[string]any{"target": "browser", "ref": "e2"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeStaleRef+":"), text)
	text, isErr = call(t, cs, "screen_type", map[string]any{"target": "browser", "ref": "e9", "text": "x"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeStaleRef+":"), text)
	assert.Empty(t, f.typed)
}

// TestScreen_AClickByPointAnswersTheRefThere holds that a click at a point answers the ref of the element there of the last read.
func TestScreen_AClickByPointAnswersTheRefThere(t *testing.T) {
	f := newFake()
	f.nodes = append(f.nodes, Node{Element: Element{Role: "link", Name: "x"}, Handle: 7})
	cs := session(t, NewManager(&source{target: f}, allow))
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	_, _ = call(t, cs, "screen_read", map[string]any{"target": "browser"})
	text, isErr := call(t, cs, "screen_click", map[string]any{"target": "browser", "x": 10, "y": 20})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"ref":"e3"`)
}

// TestScreen_TheTargetsAreListedWithTheirState holds screen_targets' answer, and that a forbidden target reads stopped.
func TestScreen_TheTargetsAreListedWithTheirState(t *testing.T) {
	var permitted atomic.Bool
	permitted.Store(true)
	cs := session(t, NewManager(&source{target: newFake()}, func(context.Context, string) bool { return permitted.Load() }))
	text, _ := call(t, cs, "screen_targets", nil)
	assert.Contains(t, text, `"target":"browser"`)
	assert.Contains(t, text, `"state":"ready"`)
	assert.Contains(t, text, `"hosts":["allowed.test"]`)
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	text, _ = call(t, cs, "screen_targets", nil)
	assert.Contains(t, text, `"state":"running"`)
	permitted.Store(false)
	text, _ = call(t, cs, "screen_targets", nil)
	assert.Contains(t, text, `"state":"stopped"`)
}

// TestScreen_AForbidClosesTheSessionWithinARound holds that a connector the decision forbids is refused at once with
// stopped, and that the round closes a target that runs though no call came.
func TestScreen_AForbidClosesTheSessionWithinARound(t *testing.T) {
	var permitted atomic.Bool
	permitted.Store(true)
	f := newFake()
	m := NewManager(&source{target: f}, func(_ context.Context, connector string) bool {
		assert.Equal(t, "screen-browser", connector)
		return permitted.Load()
	})
	cs := session(t, m)
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.False(t, f.closed.Load())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx, 20*time.Millisecond)
	permitted.Store(false)
	assert.Eventually(t, f.closed.Load, 2*time.Second, 5*time.Millisecond, "the round closes the session")
	text, isErr := call(t, cs, "screen_read", map[string]any{"target": "browser"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeStopped+":"), text)
}

// TestScreen_AForbidRefusesTheNextCallBeforeTheRound holds that a call does not wait for the round.
func TestScreen_AForbidRefusesTheNextCallBeforeTheRound(t *testing.T) {
	var permitted atomic.Bool
	permitted.Store(true)
	f := newFake()
	cs := session(t, NewManager(&source{target: f}, func(context.Context, string) bool { return permitted.Load() }))
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	permitted.Store(false)
	text, isErr := call(t, cs, "screen_click", map[string]any{"target": "browser", "x": 1, "y": 2})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeStopped+":"), text)
	assert.True(t, f.closed.Load(), "the refused call closed it")
	assert.Empty(t, f.clicked)
}

func elementsOf(t *testing.T, text string) []Element {
	t.Helper()
	var got Read
	require.NoError(t, json.Unmarshal([]byte(text), &got), text)

	return got.Elements
}

// TestScreen_ATakeOverAnswersTheBotTakenOverUntilHandBack holds that a call of the Bot during a take over answers taken-over
// and reaches nothing, that the person's input reaches the target while held and is refused when not, and that the
// Bot's calls work again after a hand back with the refs of before it stale.
func TestScreen_ATakeOverAnswersTheBotTakenOverUntilHandBack(t *testing.T) {
	f := newFake()
	m := NewManager(&source{target: f}, allow)
	cs := session(t, m)
	ctx := context.Background()
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	_, _ = call(t, cs, "screen_read", map[string]any{"target": "browser"})

	require.ErrorIs(t, m.Do(ctx, "browser", Input{Type: InputText, Text: "x"}), ErrNotHeld, "control: no input before a take over")
	require.NoError(t, m.Hold(ctx, "browser"))
	assert.ErrorIs(t, m.Hold(ctx, "browser"), ErrHeld)
	for tool, args := range map[string]map[string]any{
		"screen_read": {}, "screen_click": {"ref": "e1"}, "screen_type": {"ref": "e1", "text": "x"}, "screen_open": {"url": "https://allowed.test/"},
	} {
		args["target"] = "browser"
		text, isErr := call(t, cs, tool, args)
		assert.True(t, isErr, tool)
		assert.True(t, strings.HasPrefix(text, CodeTakenOver+":"), "%s answered %q", tool, text)
	}
	assert.Empty(t, f.clicked)
	states := m.States(ctx)
	require.Len(t, states, 1)
	assert.True(t, states[0].Held)

	require.NoError(t, m.Do(ctx, "browser", Input{Type: InputText, Text: "hello"}))
	require.NoError(t, m.Do(ctx, "browser", Input{Type: InputClick, X: 1, Y: 2}))
	require.NoError(t, m.Do(ctx, "browser", Input{Type: InputScroll, DY: 5}))
	assert.Error(t, m.Do(ctx, "browser", Input{Type: "drag"}))
	assert.Equal(t, []string{"insert:hello"}, f.typed)
	png, err := m.Frame(ctx, "browser")
	require.NoError(t, err)
	assert.Equal(t, []byte("png"), png)

	require.NoError(t, m.Release(ctx, "browser"))
	assert.ErrorIs(t, m.Release(ctx, "browser"), ErrNotHeld)
	assert.ErrorIs(t, m.Do(ctx, "browser", Input{Type: InputText, Text: "x"}), ErrNotHeld)
	text, isErr := call(t, cs, "screen_click", map[string]any{"target": "browser", "ref": "e1"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(text, CodeStaleRef+":"), "the page may have changed during the take over: %q", text)
	text, isErr = call(t, cs, "screen_read", map[string]any{"target": "browser"})
	assert.False(t, isErr, text)

	assert.ErrorIs(t, m.Hold(ctx, "phone"), ErrNoTarget)
}

type clearingSource struct {
	source
	cleared atomic.Int32
}

func (c *clearingSource) Clear(context.Context, Info) error { c.cleared.Add(1); return nil }

// TestScreen_ClearEndsTheBrowserAndEmptiesItsProfile holds that Clear closes a running target and asks its source to
// empty the profile, and that a source that cannot says so.
func TestScreen_ClearEndsTheBrowserAndEmptiesItsProfile(t *testing.T) {
	f := newFake()
	src := &clearingSource{source: source{target: f}}
	m := NewManager(src, allow)
	cs := session(t, m)
	_, _ = call(t, cs, "screen_open", map[string]any{"target": "browser", "url": "https://allowed.test/"})
	require.NoError(t, m.Clear(context.Background(), "browser", nil))
	assert.True(t, f.closed.Load())
	assert.EqualValues(t, 1, src.cleared.Load())
	assert.ErrorIs(t, NewManager(&source{target: f}, allow).Clear(context.Background(), "browser", nil), ErrNoClear)
}
