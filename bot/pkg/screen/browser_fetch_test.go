package screen

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// devtools is a browser's end of the DevTools pipe: it answers each command with an empty result, or
// with an error where the test made the method fail, keeps every command it was sent, and emits the
// events a test names.
type devtools struct {
	t       *testing.T
	toWeb   *io.PipeWriter // what the browser reads
	fromWeb *bufio.Reader  // what the browser wrote
	mu      sync.Mutex
	calls   []cdpMessage
	fail    map[string]bool
	silent  map[string]bool           // methods it never answers
	answers map[string]map[string]any // by method, an empty one where there is none
}

// pipeEnd is the pipe as the target holds it.
type pipeEnd struct {
	io.Reader
	io.Writer
	closed chan struct{}
	once   sync.Once
	closer []io.Closer
}

func (p *pipeEnd) Close() error {
	p.once.Do(func() {
		close(p.closed)
		for _, c := range p.closer {
			_ = c.Close()
		}
	})

	return nil
}

func newDevtools(t *testing.T, fail ...string) (*devtools, *pipeEnd) {
	t.Helper()
	toWebR, toWebW := io.Pipe()
	fromWebR, fromWebW := io.Pipe()
	d := &devtools{t: t, toWeb: toWebW, fromWeb: bufio.NewReader(fromWebR), fail: map[string]bool{}, answers: map[string]map[string]any{}}
	for _, m := range fail {
		d.fail[m] = true
	}
	end := &pipeEnd{Reader: toWebR, Writer: fromWebW, closed: make(chan struct{}), closer: []io.Closer{toWebR, toWebW, fromWebR, fromWebW}}
	t.Cleanup(func() { _ = end.Close() })
	go d.serve()

	return d, end
}

func (d *devtools) serve() {
	for {
		line, err := d.fromWeb.ReadBytes(0)
		if err != nil {
			return
		}
		var m cdpMessage
		if json.Unmarshal(line[:len(line)-1], &m) != nil {
			continue
		}
		d.mu.Lock()
		d.calls = append(d.calls, m)
		failing, silent, result := d.fail[m.Method], d.silent[m.Method], d.answers[m.Method]
		if of := d.answers[m.SessionID+" "+m.Method]; of != nil {
			result = of
		}
		d.mu.Unlock()
		if silent {
			continue
		}
		if result == nil {
			result = map[string]any{}
		}
		answer := map[string]any{"id": m.ID, "result": result}
		if failing {
			answer = map[string]any{"id": m.ID, "error": map[string]any{"code": -32000, "message": "refused"}}
		}
		raw, _ := json.Marshal(answer)
		// An answer is written on a goroutine of its own: the client writes a command with its lock held
		// and reads answers under the same lock, so a pipe with no buffer would hold both.
		go func() { _, _ = d.toWeb.Write(append(raw, 0)) }()
	}
}

// emit sends the browser's event.
func (d *devtools) emit(session, method string, params any) {
	d.t.Helper()
	raw, err := json.Marshal(map[string]any{"sessionId": session, "method": method, "params": params})
	require.NoError(d.t, err)
	go func() { _, _ = d.toWeb.Write(append(raw, 0)) }()
}

// tells sends what the browser says of a document of a frame, in the order it is called.
func (d *devtools) tells(session, frame, loader, name string) {
	d.t.Helper()
	raw, err := json.Marshal(map[string]any{
		"sessionId": session, "method": "Page.lifecycleEvent",
		"params": map[string]string{"frameId": frame, "loaderId": loader, "name": name},
	})
	require.NoError(d.t, err)
	_, err = d.toWeb.Write(append(raw, 0))
	require.NoError(d.t, err)
}

// answer has the browser answer method, or a session, a space and a method, with result from now on.
func (d *devtools) answer(method string, result map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.answers[method] = result
}

// sent lists the commands of method that were sent, as their params.
func (d *devtools) sent(method string) []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []map[string]any
	for _, c := range d.calls {
		if c.Method == method {
			var p map[string]any
			_ = json.Unmarshal(c.Params, &p)
			out = append(out, p)
		}
	}

	return out
}

func (d *devtools) waitFor(method string, n int) []map[string]any {
	d.t.Helper()
	require.Eventually(d.t, func() bool { return len(d.sent(method)) >= n }, 5*time.Second, 5*time.Millisecond, "waiting for %s", method)

	return d.sent(method)
}

// attach tells the target of a page that attached with session s.
func (d *devtools) attach(session, id string) {
	d.emit("", "Target.attachedToTarget", map[string]any{"sessionId": session, "targetInfo": map[string]any{"targetId": id, "type": "page"}})
}

func (d *devtools) paused(session, id, url, kind string) {
	d.emit(session, "Fetch.requestPaused", map[string]any{"requestId": id, "resourceType": kind, "request": map[string]any{"url": url}})
}

func newFilteredBrowser(t *testing.T, fail ...string) (*Browser, *devtools) {
	t.Helper()
	d, end := newDevtools(t, fail...)
	b, err := NewBrowser(context.Background(), end, []string{"Allowed.Test"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })

	return b, d
}

// TestBrowser_ATargetItCannotPutTheFilterInIsClosedAndNeverRun holds that where Fetch.enable fails
// for a page, the page is closed and is not told to run: no filter is no page (fail closed).
func TestBrowser_ATargetItCannotPutTheFilterInIsClosedAndNeverRun(t *testing.T) {
	_, d := newFilteredBrowser(t, "Fetch.enable")

	d.attach("s1", "page1")

	closed := d.waitFor("Target.closeTarget", 1)
	assert.Equal(t, "page1", closed[0]["targetId"])
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, d.sent("Runtime.runIfWaitingForDebugger"), "a target without its filter is never let run")
	assert.Empty(t, d.sent("Page.enable"))
}

// TestBrowser_ATargetWithItsFilterIsLetRunAfterTheFilterIsIn holds the order the filter relies on.
func TestBrowser_ATargetWithItsFilterIsLetRunAfterTheFilterIsIn(t *testing.T) {
	_, d := newFilteredBrowser(t)

	d.attach("s1", "page1")

	d.waitFor("Runtime.runIfWaitingForDebugger", 1)
	d.mu.Lock()
	defer d.mu.Unlock()
	var order []string
	for _, c := range d.calls {
		if c.Method == "Fetch.enable" || c.Method == "Runtime.runIfWaitingForDebugger" {
			order = append(order, c.Method)
		}
	}
	assert.Equal(t, []string{"Fetch.enable", "Runtime.runIfWaitingForDebugger"}, order)
}

// TestBrowser_TheFilterThatCannotBeInstalledIsAnErrorOfTheTarget holds that a browser that refuses
// auto-attach is not taken, and its pipe is closed.
func TestBrowser_TheFilterThatCannotBeInstalledIsAnErrorOfTheTarget(t *testing.T) {
	_, end := newDevtools(t, "Target.setAutoAttach")

	b, err := NewBrowser(context.Background(), end, []string{"allowed.test"})

	require.Error(t, err)
	assert.Nil(t, b)
	select {
	case <-end.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the pipe of a target that was not taken stayed open")
	}
}

// TestBrowser_RequestsPassTheFilterByTheirSchemeAndHost holds that onEvent continues a request of
// an http or https address on the target's list, whatever its case, and fails any other with
// BlockedByClient: a redirect arrives as a request of its own, so one to a forbidden scheme is failed
// as an open of it is.
func TestBrowser_RequestsPassTheFilterByTheirSchemeAndHost(t *testing.T) {
	_, d := newFilteredBrowser(t)
	cases := []struct {
		id, url, kind string
		pass          bool
	}{
		{"1", "https://allowed.test/a", "Document", true},
		{"2", "HTTPS://ALLOWED.TEST/a", "Document", true},
		{"3", "file:///etc/passwd", "Document", false},
		{"4", "chrome://settings", "Document", false},
		{"5", "javascript:alert(1)", "Document", false},
		{"6", "data:text/html,hi", "Document", false},
		{"7", "about:srcdoc", "Document", false},
		{"8", "http://127.0.0.1/", "Document", false},
		{"9", "https://other.test/", "Image", false},
		{"10", "ftp://allowed.test/", "Document", false},
		{"11", "data:image/png;base64,AA==", "Image", true},
		{"12", "about:blank", "Document", true},
	}

	for _, c := range cases {
		d.paused("s1", c.id, c.url, c.kind)
	}

	require.Eventually(t, func() bool {
		return len(d.sent("Fetch.continueRequest"))+len(d.sent("Fetch.failRequest")) == len(cases)
	}, 5*time.Second, 5*time.Millisecond)
	passed, failed := map[string]bool{}, map[string]bool{}
	for _, p := range d.sent("Fetch.continueRequest") {
		passed[p["requestId"].(string)] = true
	}
	for _, p := range d.sent("Fetch.failRequest") {
		failed[p["requestId"].(string)] = true
		assert.Equal(t, "BlockedByClient", p["errorReason"])
	}
	for _, c := range cases {
		assert.Equal(t, c.pass, passed[c.id], "%s is continued", c.url)
		assert.Equal(t, !c.pass, failed[c.id], "%s is failed", c.url)
	}
}

// navigating is a page that was sent to an address: done has what Navigate answers.
func navigating(t *testing.T, answer map[string]any) (d *devtools, done chan error) {
	t.Helper()
	b, d := newFilteredBrowser(t)
	d.answer("Page.navigate", answer)
	d.attach("s1", "page1")
	d.waitFor("Runtime.runIfWaitingForDebugger", 1)
	require.Eventually(t, func() bool { _, err := b.session("page1"); return err == nil }, 5*time.Second, 5*time.Millisecond)
	done = make(chan error, 1)
	go func() { done <- b.Navigate(context.Background(), "page1", "https://allowed.test/") }()
	d.waitFor("Page.navigate", 1)

	return d, done
}

func ended(t *testing.T, done chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the navigation did not end")
		return nil
	}
}

func goesOn(t *testing.T, done chan error, why string) {
	t.Helper()
	require.Never(t, func() bool { return len(done) > 0 }, 50*time.Millisecond, 5*time.Millisecond, why)
}

// A script of the page may go on to an address the target does not open.
func TestBrowser_ANavigationThatWentOnToAForbiddenSchemeIsRefused(t *testing.T) {
	d, done := navigating(t, map[string]any{"loaderId": "new"})
	d.tells("s1", "page1", "new", "init")
	d.paused("s1", "r1", "file:///etc/passwd", "Document")
	d.waitFor("Fetch.failRequest", 1)
	goesOn(t, done, "no document has loaded")
	d.tells("s1", "page1", "error page", "init")
	d.tells("s1", "page1", "error page", "load")
	var refused *Error
	require.ErrorAs(t, ended(t, done), &refused)
	assert.Equal(t, CodeSiteRefused, refused.Code)
}

func TestBrowser_ANavigationEndsOnceItsOwnDocumentHasLoaded(t *testing.T) {
	d, done := navigating(t, map[string]any{"loaderId": "new"})
	d.tells("s1", "page1", "error page of the one before", "init")
	d.tells("s1", "page1", "error page of the one before", "load")
	goesOn(t, done, "that is the document before")
	d.tells("s1", "page1", "new", "init")
	d.tells("s1", "frame of the page", "inner", "init")
	d.tells("s1", "frame of the page", "inner", "load")
	goesOn(t, done, "that is a frame in it")
	d.tells("s1", "page1", "new", "load")
	require.NoError(t, ended(t, done))
}

func TestBrowser_ANavigationToAPlaceInThePageEndsThere(t *testing.T) {
	d, done := navigating(t, nil)
	goesOn(t, done, "it is not there yet")
	d.emit("s1", "Page.navigatedWithinDocument", map[string]any{"frameId": "page1"})
	require.NoError(t, ended(t, done))
}

// Nothing loads of a download, nor of an answer with no content.
func TestBrowser_ANavigationThatFailedWaitsForNoDocument(t *testing.T) {
	_, done := navigating(t, map[string]any{"loaderId": "new", "errorText": "net::ERR_ABORTED"})
	require.ErrorContains(t, ended(t, done), "net::ERR_ABORTED")
}

// TestAdoptBrowser_TheBrowserMaySpeakAtOnce is of -race: an event that comes first finds the client made.
func TestAdoptBrowser_TheBrowserMaySpeakAtOnce(t *testing.T) {
	d, end := newDevtools(t)
	d.paused("s1", "1", "http://allowed.test/", "Document")
	b, err := AdoptBrowser(context.Background(), end, []string{"allowed.test"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })
	assert.Equal(t, "1", d.waitFor("Fetch.continueRequest", 1)[0]["requestId"])
}

// A frame that another process draws is in no frame tree of its page: its own session is asked, until the
// browser says that it is gone.
func TestBrowser_DrawnAsksTheFramesOfOtherProcessesToo(t *testing.T) {
	b, d := newFilteredBrowser(t)
	at := func(url string) map[string]any {
		return map[string]any{"frameTree": map[string]any{"frame": map[string]any{"url": url}}}
	}
	d.answer("s1 Page.getFrameTree", at("https://allowed.test/"))
	d.answer("s2 Page.getFrameTree", at("https://other.test/"))
	d.answer("s3 Page.getFrameTree", at("blob:https://deeper.test/4a"))
	d.attach("s1", "page1")
	d.waitFor("Runtime.runIfWaitingForDebugger", 1)
	frame := func(parent, session, id string) {
		d.emit(parent, "Target.attachedToTarget", map[string]any{"sessionId": session, "targetInfo": map[string]any{"targetId": id, "type": "iframe"}})
	}
	frame("s1", "s2", "frame2")
	d.waitFor("Runtime.runIfWaitingForDebugger", 2)
	frame("s2", "s3", "frame3")
	d.waitFor("Runtime.runIfWaitingForDebugger", 3)

	hosts, err := b.Drawn(t.Context(), "page1")
	require.NoError(t, err)
	assert.Equal(t, []string{"allowed.test", "other.test", "deeper.test"}, hosts)

	d.emit("s1", "Target.detachedFromTarget", map[string]any{"sessionId": "s2"})
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		hosts, err := b.Drawn(t.Context(), "page1")
		assert.NoError(c, err)
		assert.Equal(c, []string{"allowed.test"}, hosts)
	}, 5*time.Second, 5*time.Millisecond)
}

// A navigation the browser never answers ends, and the tab is told to stop loading.
func TestBrowser_ANavigationNeverAnsweredEnds(t *testing.T) {
	b, d := newFilteredBrowser(t)
	d.attach("s1", "page1")
	d.waitFor("Runtime.runIfWaitingForDebugger", 1)
	d.mu.Lock()
	d.silent = map[string]bool{"Page.navigate": true}
	d.mu.Unlock()
	b.within = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := b.Navigate(ctx, "page1", "https://allowed.test/")

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, ctx.Err(), "the navigation's own bound ended it")
	d.waitFor("Page.stopLoading", 1)
}
