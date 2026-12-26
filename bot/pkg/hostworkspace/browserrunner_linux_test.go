package hostworkspace

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/screen"
)

// echoing is a browser that says each message it is sent.
var echoing = []string{"sh", "-c", "cat <&3 >&4"}

// browserRunners are runners that outlive the place, and what starts them.
func browserRunners(t *testing.T) (BrowserRunners, *units) {
	t.Helper()
	cfg := testConfig(t)
	u := &units{}
	started := cfg

	return BrowserRunners{Sandbox: newBrowserSandbox(t), Dir: cfg.RunnersDir, Start: u.start(t, &started), Version: "1.0"}, u
}

// says writes messages to the browser, which says them, and reads them back.
func exchange(t *testing.T, b *HeldBrowser, messages ...string) {
	t.Helper()
	for _, message := range messages {
		_, err := b.Write([]byte(message + "\x00"))
		require.NoError(t, err)
		require.Equal(t, message, next(t, b))
	}
}

func next(t *testing.T, b *HeldBrowser) string {
	t.Helper()
	require.NoError(t, b.pipe.SetReadDeadline(time.Now().Add(10*time.Second)))
	message, err := bufio.NewReader(oneByte{b}).ReadString(0)
	require.NoError(t, err)

	return message[:len(message)-1]
}

// oneByte reads no further than it is asked, so that a reader made anew misses nothing.
type oneByte struct{ from *HeldBrowser }

func (o oneByte) Read(p []byte) (int, error) { return o.from.Read(p[:1]) }

func attached(session string) string {
	return fmt.Sprintf(`{"method":"Target.attachedToTarget","params":{"sessionId":%q}}`, session)
}

func paused(session, request string) string {
	return fmt.Sprintf(`{"method":"Fetch.requestPaused","sessionId":%q,"params":{"requestId":%q}}`, session, request)
}

func taken(t *testing.T, r BrowserRunners) *HeldBrowser {
	t.Helper()
	running, err := r.Running(t.Context())
	require.NoError(t, err)
	require.Len(t, running, 1)
	t.Cleanup(func() { _ = running[0].Close() })

	return running[0]
}

func TestBrowserRunners_ABrowserRunsOnAndTellsTheNextPlaceWhatItWaitsWith(t *testing.T) {
	r, u := browserRunners(t)
	before, err := r.start(t.Context(), "ada", browserSpec(t, "allowed.test"), json.RawMessage(`{"bot":"ada"}`), echoing)
	require.NoError(t, err)
	exchange(
		t, before, attached("one"), attached("two"), attached("gone"), paused("one", "a"), paused("one", "b"), paused("two", "a"), paused("gone", "a"),
		`{"method":"Target.detachedFromTarget","params":{"sessionId":"gone"}}`,
		`{"id":1,"method":"Fetch.continueRequest","sessionId":"one","params":{"requestId":"a"}}`,
		`{"id":2,"method":"Fetch.failRequest","sessionId":"two","params":{"requestId":"a"}}`,
	)
	require.NoError(t, before.Keep(json.RawMessage(`{"tab":"t"}`)))
	_, err = before.Write([]byte(`{"id":3,"cut":`))
	require.NoError(t, err)
	state, err := before.runner.state(t.Context())
	require.NoError(t, err)
	before.Leave()
	require.NoError(t, before.Close(), "one that was left is not ended")

	b := taken(t, r)
	assert.JSONEq(t, `{"bot":"ada"}`, string(b.Label()))
	assert.JSONEq(t, `{"tab":"t"}`, string(b.Note()))
	assert.Equal(t, []string{"allowed.test"}, b.Hosts())
	assert.Equal(t, "1.0", b.Version())
	require.NoError(t, b.Attach(t.Context()))
	assert.Equal(t, attached("one"), next(t, b))
	assert.Equal(t, attached("two"), next(t, b))
	assert.Equal(t, paused("one", "b"), next(t, b))
	exchange(t, b, `{"id":4}`)
	now, err := b.runner.state(t.Context())
	require.NoError(t, err)
	assert.Equal(t, state.PID, now.PID)
	assert.Len(t, u.all(), 1)

	require.NoError(t, b.Close())
	<-b.Done()
	// Close ends the whole group and waits for its leader; init reaps the rest in its own time, and a member
	// that is dying still answers signal 0.
	assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(-now.PID, 0), syscall.ESRCH) },
		10*time.Second, 20*time.Millisecond, "no process of the group is left")
	running, err := r.Running(t.Context())
	require.NoError(t, err)
	assert.Empty(t, running)
}

// toldAnew has a browser held by nobody say messages, and answers what the next caller is told until a word of its
// own.
func toldAnew(t *testing.T, messages ...string) []string {
	t.Helper()
	r, _ := browserRunners(t)
	// It says each line of the file once it has read a command, and then whatever it is sent.
	spec := browserSpec(t)
	script := filepath.Join(spec.Profile, "says")
	require.NoError(t, os.WriteFile(script, []byte(strings.Join(messages, "\x00")+"\x00"), 0o600))
	before, err := r.start(t.Context(), "ada", spec, json.RawMessage(`{}`),
		[]string{"sh", "-c", "sleep 0.3; cat " + browserProfilePath + "/says >&4; cat <&3 >&4"})
	require.NoError(t, err)
	before.Leave()
	b := taken(t, r)
	time.Sleep(time.Second) // it says them meanwhile
	require.NoError(t, b.Attach(t.Context()))
	_, err = b.Write([]byte(`{"id":7}` + "\x00"))
	require.NoError(t, err)
	require.NoError(t, b.pipe.SetReadDeadline(time.Now().Add(20*time.Second)))
	from := bufio.NewReader(b)
	var told []string
	for {
		message, err := from.ReadString(0)
		require.NoError(t, err)
		if message = message[:len(message)-1]; message == `{"id":7}` {
			return told
		}
		told = append(told, message)
	}
}

func TestBrowserRunners_ARequestItsPageCancelledIsNotToldAgain(t *testing.T) {
	held := func(request, network string) string {
		return fmt.Sprintf(`{"method":"Fetch.requestPaused","sessionId":"one","params":{"requestId":%q,"networkId":%q}}`, request, network)
	}
	assert.Equal(t, []string{attached("one"), held("b", "2"), paused("one", "c")}, toldAnew(
		t, attached("one"), held("a", "1"), held("b", "2"), paused("one", "c"),
		`{"method":"Network.loadingFailed","sessionId":"one","params":{"requestId":"1","canceled":true}}`,
		`{"method":"Network.loadingFailed","sessionId":"one","params":{"requestId":"","canceled":true}}`,
	))
}

func TestBrowserRunners_ARequestPastWhatIsKeptFails(t *testing.T) {
	messages := []string{attached("one")}
	for i := range maxHeldRequests + 2 {
		messages = append(messages, paused("one", strconv.Itoa(i)))
	}
	// The browser of the test says the runner's own command back.
	failed := func(request string) string {
		return fmt.Sprintf(`{"id":2147483647,"method":"Fetch.failRequest","params":{"errorReason":"BlockedByClient","requestId":%q},"sessionId":"one"}`, request)
	}
	told := toldAnew(t, messages...)
	assert.Equal(t, messages[:maxHeldRequests+1], told[:maxHeldRequests+1])
	for _, late := range told[maxHeldRequests+1:] { // where the caller came before they were said back
		assert.Contains(t, []string{failed("1000"), failed("1001")}, late)
	}
}

func TestHeldPipe_KeepsSoManyRequestsAndSoMuchOfThem(t *testing.T) {
	h := &heldPipe{}
	hear := func(message string) (bool, string) {
		theirs, refusal := h.heard([]byte(message + "\x00"))
		return theirs, string(refusal)
	}
	for i := range maxHeldRequests {
		theirs, refusal := hear(paused("one", strconv.Itoa(i)))
		require.True(t, theirs)
		require.Empty(t, refusal)
	}
	theirs, refusal := hear(paused("one", "over"))
	assert.False(t, theirs)
	assert.JSONEq(t, `{"id":2147483647,"sessionId":"one","method":"Fetch.failRequest","params":{"requestId":"over","errorReason":"BlockedByClient"}}`, strings.TrimSuffix(refusal, "\x00"))
	theirs, _ = hear(`{"id":2147483647,"result":{},"sessionId":"one"}`)
	assert.False(t, theirs, "the answer is the runner's")
	theirs, _ = hear(`{"id":8,"result":{}}`)
	assert.True(t, theirs)
	for _, event := range []string{"requestWillBeSent", "requestWillBeSentExtraInfo", "responseReceivedExtraInfo", "loadingFailed"} {
		theirs, _ = hear(`{"method":"Network.` + event + `","sessionId":"one","params":{"requestId":"x","headers":{"Cookie":"c"}}}`)
		assert.False(t, theirs, event)
	}
	h.answered("one", "0")
	_, refusal = hear(paused("one", "next"))
	assert.Empty(t, refusal, "one was answered")
	hear(`{"method":"Target.detachedFromTarget","params":{"sessionId":"one"}}`)
	assert.Zero(t, h.requests)
	assert.Zero(t, h.size)

	long := func(request, field string) string {
		return fmt.Sprintf(`{"method":"Fetch.requestPaused","sessionId":"one","params":{"requestId":%q,"request":{"url":"http://allowed.test/",%q:%q}}}`,
			request, field, strings.Repeat("0", maxHeldBytes/2))
	}
	for i := range 4 {
		_, refusal = hear(long(strconv.Itoa(i), "postData"))
		require.Empty(t, refusal, "a body is not kept")
	}
	assert.Less(t, h.size, 1<<10)
	assert.JSONEq(t, `{"method":"Fetch.requestPaused","sessionId":"one","params":{"requestId":"0","request":{"url":"http://allowed.test/"}}}`,
		strings.TrimSuffix(string(h.told[0].raw), "\x00"))
	_, refusal = hear(long("a", "headers"))
	require.Empty(t, refusal)
	_, refusal = hear(long("b", "headers"))
	assert.NotEmpty(t, refusal)
}

func TestBrowserRunners_ACallerThatHangsKeepsThePipeFromNoOther(t *testing.T) {
	r, _ := browserRunners(t)
	before, err := r.start(t.Context(), "ada", browserSpec(t), json.RawMessage(`{}`), echoing)
	require.NoError(t, err)
	exchange(t, before, attached("one"))
	// It reads nothing of what the browser says, which is more than a socket and a pipe hold.
	go func() {
		for err := error(nil); err == nil; {
			_, err = before.Write([]byte(`{"long":"` + strings.Repeat("0", 1<<20) + `"}` + "\x00"))
		}
	}()
	time.Sleep(200 * time.Millisecond)
	b := taken(t, r)
	require.NoError(t, b.Attach(t.Context()))
	assert.Equal(t, attached("one"), next(t, b))
	_, err = b.Write([]byte(`{"id":2}` + "\x00"))
	require.NoError(t, err)
	message := ""
	for range 4 { // what was said to the one before may come first
		if message = next(t, b); message == `{"id":2}` {
			break
		}
	}
	assert.Less(t, len(message), 1<<20)
}

func TestBrowserRunners_TheRunnerEndsWithItsBrowser(t *testing.T) {
	r, u := browserRunners(t)
	b, err := r.start(t.Context(), "ada", browserSpec(t), json.RawMessage(`{}`), []string{"true"})
	if err == nil {
		t.Cleanup(func() { _ = b.Close() })
	}
	select {
	case <-u.all()[0].gone:
	case <-time.After(10 * time.Second):
		t.Fatal("the runner goes on without its browser")
	}
	assert.NoDirExists(t, filepath.Join(r.dir("ada"), runnerEgressName))
}

func TestBrowserRunners_EndsOneItCannotTakeOver(t *testing.T) {
	r, u := browserRunners(t)
	b, err := r.start(t.Context(), "ada", browserSpec(t), json.RawMessage(`{}`), echoing)
	require.NoError(t, err)
	b.Leave()
	require.NoError(t, u.all()[0].cmd.Process.Signal(syscall.SIGUSR1)) // a later protocol
	require.Eventually(t, func() bool {
		running, err := r.Running(t.Context())
		for _, one := range running {
			one.Leave()
		}
		return err != nil
	}, 5*time.Second, 10*time.Millisecond)
	select {
	case <-u.all()[0].gone:
	case <-time.After(10 * time.Second):
		t.Fatal("it goes on")
	}
	require.NoError(t, os.MkdirAll(filepath.Join(r.Dir, "browser-nobody"), 0o700))
	running, err := r.Running(t.Context())
	require.NoError(t, err)
	assert.Empty(t, running)
}

// testSite serves a page that says which load of it this is and counts, ten times a second, the requests it was
// answered.
func testSite() string {
	var loads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tick":
		case "/cancels":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<h1>cancels</h1><script>
setInterval(() => { const c = new AbortController(); fetch("/tick?cancelled", {signal: c.signal}).catch(() => {}); setTimeout(() => c.abort(), 20); }, 50);
</script>`)
		case "/away":
			http.Redirect(w, r, "http://other.test/", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, `<h1>load %d</h1><h2>0</h2><script>
let n = 0;
setInterval(() => fetch("/tick", {cache: "no-store"}).then(() => { document.querySelector("h2").textContent = ++n; }), 100);
</script>`, loads.Add(1))
		}
	}))

	return server.Listener.Addr().String()
}

// TestBrowserRunners_TheRealBrowsersPageGoesOn has the pinned browser driven by one client and then another.
func TestBrowserRunners_TheRealBrowsersPageGoesOn(t *testing.T) {
	build := os.Getenv(browserBuildVariable)
	if build == "" {
		t.Skipf("%s names no chrome-headless-shell build", browserBuildVariable)
	}
	r, _ := browserRunners(t)
	spec := browserSpec(t, publicName)
	spec.Executable = build
	before, err := r.StartBrowser(t.Context(), "ada", spec, json.RawMessage(`{}`))
	require.NoError(t, err)
	first, err := screen.NewBrowser(t.Context(), before, before.Hosts())
	require.NoError(t, err)
	tab, err := first.Open(t.Context(), "http://"+publicName+"/")
	require.NoError(t, err)
	page := func(b *screen.Browser) (load string, ticks int) {
		got, err := b.Read(t.Context(), tab.ID)
		require.NoError(t, err)
		for _, n := range got.Nodes {
			if n.Role == "heading" && strings.HasPrefix(n.Name, "load") {
				load = n.Name
			} else if n.Role == "heading" {
				ticks, _ = strconv.Atoi(n.Name)
			}
		}

		return load, ticks
	}
	ticking := func(b *screen.Browser, over int) {
		require.Eventually(t, func() bool { _, ticks := page(b); return ticks > over }, 10*time.Second, 50*time.Millisecond)
	}
	ticking(first, 2)
	load, _ := page(first)
	require.Equal(t, "load 1", load)
	before.Leave()
	time.Sleep(time.Second) // its requests wait meanwhile

	b := taken(t, r)
	require.NoError(t, b.Attach(t.Context()))
	second, err := screen.AdoptBrowser(t.Context(), b, b.Hosts())
	require.NoError(t, err)
	load, ticks := page(second)
	assert.Equal(t, "load 1", load)
	ticking(second, ticks+15)
	require.Error(t, second.Navigate(t.Context(), tab.ID, "http://"+publicName+"/away"), "the hosts it reaches are the same")
	require.NoError(t, second.Navigate(t.Context(), tab.ID, "http://"+publicName+"/"))
	load, _ = page(second)
	assert.Equal(t, "load 2", load)
}

// TestBrowserRunners_TheRealBrowsersCancelledRequestsAreNotToldAgain has a page start and cancel requests while
// nobody drives its browser.
func TestBrowserRunners_TheRealBrowsersCancelledRequestsAreNotToldAgain(t *testing.T) {
	build := os.Getenv(browserBuildVariable)
	if build == "" {
		t.Skipf("%s names no chrome-headless-shell build", browserBuildVariable)
	}
	r, _ := browserRunners(t)
	spec := browserSpec(t, publicName)
	spec.Executable = build
	before, err := r.StartBrowser(t.Context(), "ada", spec, json.RawMessage(`{}`))
	require.NoError(t, err)
	first, err := screen.NewBrowser(t.Context(), before, before.Hosts())
	require.NoError(t, err)
	_, err = first.Open(t.Context(), "http://"+publicName+"/cancels")
	require.NoError(t, err)
	before.Leave()
	time.Sleep(2 * time.Second) // some forty requests

	b := taken(t, r)
	require.NoError(t, b.Attach(t.Context()))
	require.NoError(t, b.pipe.SetReadDeadline(time.Now().Add(300*time.Millisecond)))
	said, _ := io.ReadAll(b)
	held := strings.Count(string(said), `"Fetch.requestPaused"`)
	assert.NotContains(t, string(said), `"method":"Network.`, "a request's headers and cookies")
	assert.Positive(t, held)
	assert.Less(t, held, 15, "those of the moment alone")
}
