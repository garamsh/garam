package screen

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// browserBuildVariable names the pinned chrome-headless-shell the browser tests run; they skip where it is unset.
const browserBuildVariable = "GARAM_BOT_BROWSER"

const (
	allowedHost = "allowed.test"
	otherHost   = "other.test"
	secretValue = "hunter2-the-password"
)

var publicAddr = netip.MustParseAddr("93.184.216.34")

// TestMain lets the test binary be the sandbox's guest helper, as garam-bot is in a place.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "sandbox-guest" {
		os.Exit(guest.Main(os.Args[2:], os.Stderr))
	}
	os.Exit(m.Run())
}

// page is a page of the site the tests serve at the public address inside the sandbox's network.
func page(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/redirect-loopback":
		http.Redirect(w, r, "http://127.0.0.1:1/", http.StatusFound)
	case "/redirect-other":
		http.Redirect(w, r, "http://"+otherHost+"/", http.StatusFound)
	case "/redirect-file":
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	case "/hang":
		<-r.Context().Done()
	case "/jumps":
		fmt.Fprintf(w, `<html><body>Jumping<script>setTimeout(() => location = "http://%s/hang", 100)</script></body></html>`, otherHost)
	case "/framed":
		fmt.Fprintf(w, `<html><body><iframe src="/"></iframe><iframe src="http://%s/"></iframe></body></html>`, otherHost)
	case "/many":
		var b strings.Builder
		b.WriteString("<html><body>")
		for i := range 600 {
			fmt.Fprintf(&b, "<button>b%d</button>", i)
		}
		fmt.Fprint(w, b.String(), "</body></html>")
	default:
		fmt.Fprintf(w, `<html><head><title>Home</title></head><body>
<h1>Hello page</h1>
<button onclick="document.getElementById('out').textContent='clicked'">Go</button>
<label>Name <input id="name" type="text" aria-label="Name"></label>
<input type="password" aria-label="Secret" value=%q>
<p id="out">idle</p>
<a href="/other">Next</a>
<div style="height:3000px"></div>
</body></html>`, secretValue)
	}
}

type site struct {
	server *httptest.Server
	mu     sync.Mutex
	hosts  []string
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hosts = append(s.hosts, r.Host)
		s.mu.Unlock()
		page(w, r)
	}))
	t.Cleanup(s.server.Close)

	return s
}

func (s *site) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.hosts...)
}

// network resolves the two test names to the public address, where the test's own server answers.
func (s *site) network() hostnet.Net {
	return hostnet.Net{
		LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host == allowedHost || host == otherHost {
				return []netip.Addr{publicAddr}, nil
			}
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		},
		DialAddr: func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			if addr.Addr() != publicAddr {
				return nil, fmt.Errorf("the test network has no route to %s", addr)
			}
			var d net.Dialer
			return d.DialContext(ctx, "tcp", s.server.Listener.Addr().String())
		},
	}
}

// requireSandbox skips on a host that refuses bubblewrap its namespaces, unless GARAM_BOT_REQUIRE_USERNS says it must admit them.
func requireSandbox(t *testing.T) {
	t.Helper()
	skip := func(reason string) {
		if os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
			t.Fatalf("GARAM_BOT_REQUIRE_USERNS is set but %s", reason)
		}
		t.Skip(reason)
	}
	if os.Getuid() == 0 {
		t.Skip("the host sandbox does not run as root")
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		skip("bubblewrap is not installed")
		return
	}
	if out, err := exec.Command(bwrap, "--unshare-user", "--unshare-net", "--ro-bind", "/", "/", "true").CombinedOutput(); err != nil {
		skip(fmt.Sprintf("this host refuses bubblewrap its namespaces: %v: %s", err, strings.TrimSpace(string(out))))
	}
}

type sandboxSource struct {
	t    *testing.T
	site *site
	hub  *hostworkspace.Sandbox
	root string
}

func (s *sandboxSource) Targets(context.Context) []Info {
	return []Info{{Kind: "browser", Hosts: []string{allowedHost}}}
}

func (s *sandboxSource) Start(ctx context.Context, info Info) (Target, error) {
	for _, d := range []string{"profile", "downloads"} {
		if err := os.MkdirAll(s.root+"/"+d, 0o700); err != nil {
			return nil, err
		}
	}
	b, err := s.hub.StartBrowser(hostworkspace.BrowserSpec{
		Executable: os.Getenv(browserBuildVariable), Profile: s.root + "/profile", Downloads: s.root + "/downloads",
		Hosts: info.Hosts, RuntimeDir: s.root, Network: s.site.network(),
	})
	if err != nil {
		return nil, err
	}

	return NewBrowser(ctx, b, info.Hosts)
}

// driven is a browser of the pinned build with both test sites open to it, driven as a Manager drives one.
func driven(t *testing.T) (*site, *Browser) {
	t.Helper()
	source := sandbox(t)
	target, err := source.Start(within(t), Info{Kind: "browser", Hosts: []string{allowedHost, otherHost}})
	require.NoError(t, err)
	b, ok := target.(*Browser)
	require.True(t, ok)
	t.Cleanup(func() { _ = b.Close() })

	return source.site, b
}

// sandboxed is a client of a Manager whose browser is the pinned build in the bundle 3 sandbox.
func sandboxed(t *testing.T) (*mcp.ClientSession, *site) {
	t.Helper()
	source := sandbox(t)
	m := NewManager(source, allow)
	t.Cleanup(m.Close)

	return session(t, m), source.site
}

// sandbox is a source of browsers of the pinned build in the bundle 3 sandbox.
func sandbox(t *testing.T) *sandboxSource {
	t.Helper()
	build := os.Getenv(browserBuildVariable)
	if build == "" && os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
		t.Fatalf("GARAM_BOT_REQUIRE_USERNS is set but %s names no chrome-headless-shell build", browserBuildVariable)
	}
	if build == "" {
		t.Skipf("%s names no chrome-headless-shell build", browserBuildVariable)
	}
	requireSandbox(t)
	helper, err := os.Executable()
	require.NoError(t, err)
	hub, err := hostworkspace.NewSandbox(hostworkspace.SandboxConfig{Helper: helper, HelperArgs: []string{"sandbox-guest"}})
	require.NoError(t, err)
	root, err := os.MkdirTemp("/tmp", "sc")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })

	return &sandboxSource{t: t, site: newSite(t), hub: hub, root: root}
}

func within(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)

	return ctx
}

func browse(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	args["target"] = "browser"

	return call(t, cs, tool, args)
}

// TestScreen_WorksAPageServedInTheSandbox holds each tool against a page served through the browser sandbox: open, read, click
// by ref and by point, type, scroll, screenshot, tabs and navigate, and that a password field's value is not answered.
func TestScreen_WorksAPageServedInTheSandbox(t *testing.T) {
	cs, _ := sandboxed(t)
	text, isErr := browse(t, cs, "screen_open", map[string]any{"url": "http://" + allowedHost + "/"})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"url":"http://allowed.test/"`)

	text, isErr = browse(t, cs, "screen_read", nil)
	require.False(t, isErr, text)
	assert.Contains(t, text, `"host":"allowed.test"`)
	assert.Contains(t, text, "Hello page")
	assert.Contains(t, text, `"role":"button"`)
	assert.Contains(t, text, `"truncated":false`)
	assert.NotContains(t, text, secretValue, "a password field's value is never answered")
	assert.NotContains(t, text, "•", "nor its masked form")

	ref := func(role, name string) string {
		t.Helper()
		var found string
		for _, e := range elementsOf(t, text) {
			if e.Role == role && e.Name == name {
				found = e.Ref
			}
		}
		require.NotEmpty(t, found, "no %s named %s in %s", role, name, text)
		return found
	}
	secret := ref("textbox", "Secret")
	for _, e := range elementsOf(t, text) {
		if e.Ref == secret {
			assert.Empty(t, e.Value)
		}
	}

	out, isErr := browse(t, cs, "screen_click", map[string]any{"ref": ref("button", "Go")})
	require.False(t, isErr, out)
	out, isErr = browse(t, cs, "screen_type", map[string]any{"ref": ref("textbox", "Name"), "text": "Ada"})
	require.False(t, isErr, out)

	text, isErr = browse(t, cs, "screen_read", nil)
	require.False(t, isErr, text)
	assert.Contains(t, text, "clicked", "the click ran the page's handler")
	assert.Contains(t, text, `"value":"Ada"`, "the text is in the field")

	// The old refs are stale now, and the read gave new ones.
	out, isErr = browse(t, cs, "screen_click", map[string]any{"ref": "e9999"})
	assert.True(t, isErr)
	assert.True(t, strings.HasPrefix(out, CodeStaleRef+":"), out)

	var button Element
	for _, e := range elementsOf(t, text) {
		if e.Role == "button" && e.Name == "Go" {
			button = e
		}
	}
	require.NotZero(t, button.Bounds.Width)
	out, isErr = browse(t, cs, "screen_click", map[string]any{"x": button.Bounds.X + button.Bounds.Width/2, "y": button.Bounds.Y + button.Bounds.Height/2})
	require.False(t, isErr, out)
	assert.Contains(t, out, `"ref":"`+button.Ref+`"`, "a click by point answers the ref there")

	out, isErr = browse(t, cs, "screen_scroll", map[string]any{"dy": 400})
	require.False(t, isErr, out)

	res, err := cs.CallTool(within(t), &mcp.CallToolParams{Name: "screen_screenshot", Arguments: map[string]any{"target": "browser"}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	img, ok := res.Content[0].(*mcp.ImageContent)
	require.True(t, ok)
	assert.Equal(t, "image/png", img.MIMEType)
	assert.Equal(t, []byte("\x89PNG"), img.Data[:4])

	out, isErr = browse(t, cs, "browser_tabs", nil)
	require.False(t, isErr, out)
	assert.Contains(t, out, "allowed.test")
	out, isErr = browse(t, cs, "browser_navigate", map[string]any{"url": "http://" + allowedHost + "/next"})
	require.False(t, isErr, out)
}

// TestScreen_ReadsAtMostFiveHundredElements holds the bound of screen_read and its truncated.
func TestScreen_ReadsAtMostFiveHundredElements(t *testing.T) {
	cs, _ := sandboxed(t)
	text, isErr := browse(t, cs, "screen_open", map[string]any{"url": "http://" + allowedHost + "/many"})
	require.False(t, isErr, text)
	text, isErr = browse(t, cs, "screen_read", nil)
	require.False(t, isErr, text)
	assert.Len(t, elementsOf(t, text), MaxElements)
	assert.Contains(t, text, `"truncated":true`)
}

// TestScreen_RefusesARedirectToTheLoopbackAndToAHostOffTheList holds that a redirect that leaves the target's hosts is refused
// as an open is, and that the refused host is never asked.
func TestScreen_RefusesARedirectToTheLoopbackAndToAHostOffTheList(t *testing.T) {
	cs, site := sandboxed(t)
	for _, path := range []string{"/redirect-loopback", "/redirect-other", "/redirect-file"} {
		text, isErr := browse(t, cs, "screen_open", map[string]any{"url": "http://" + allowedHost + path})
		assert.True(t, isErr, path)
		assert.True(t, strings.HasPrefix(text, CodeSiteRefused+":"), "%s answered %q", path, text)
	}
	assert.NotContains(t, site.asked(), otherHost, "the browser never asked the host off the list")
	text, isErr := browse(t, cs, "browser_tabs", nil)
	require.False(t, isErr, text)
	assert.NotContains(t, text, "127.0.0.1")
}

// TestScreen_RefusesTheSchemesBeforeTheBrowserIsAsked holds each refusal against the real browser too: the sandbox never
// started for an address that was refused.
func TestScreen_RefusesTheSchemesBeforeTheBrowserIsAsked(t *testing.T) {
	cs, site := sandboxed(t)
	for _, address := range []string{"file:///etc/passwd", "chrome://version", "javascript:alert(1)", "data:text/html,x", "about:config"} {
		text, isErr := browse(t, cs, "screen_open", map[string]any{"url": address})
		assert.True(t, isErr, address)
		assert.True(t, strings.HasPrefix(text, CodeSiteRefused+":"), "%s answered %q", address, text)
	}
	assert.Empty(t, site.asked())
}

// A tab that is on its way to a site that does not answer still shows the page before: that page is what is
// asked about, or the tab says nothing and nothing of it is shown. It is so for a navigation the Bot gave up
// and for one the page began itself.
func TestTabs_NameThePageThatIsShownWhileAnotherOpens(t *testing.T) {
	hang := "http://" + otherHost + "/hang"
	for name, leave := range map[string]func(t *testing.T, b *Browser, tab string) string{
		"a navigation that was given up": func(t *testing.T, b *Browser, tab string) string {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			require.Error(t, b.Navigate(ctx, tab, hang))
			return "/"
		},
		"a page that goes on by itself": func(t *testing.T, b *Browser, tab string) string {
			require.NoError(t, b.Navigate(within(t), tab, "http://"+allowedHost+"/jumps"))
			time.Sleep(2 * time.Second)
			return "/jumps"
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, b := driven(t)
			tab, err := b.Open(within(t), "http://"+allowedHost+"/")
			require.NoError(t, err)
			leave(t, b, tab.ID)

			tabs, err := b.Tabs(within(t))
			require.NoError(t, err)
			for _, listed := range tabs {
				if listed.ID == tab.ID {
					t.Logf("the browser lists the tab at %s", listed.URL)
				}
			}
			hosts, err := b.Drawn(within(t), tab.ID)
			t.Logf("the tab says it shows %v, %v", hosts, err)
			if name == "a navigation that was given up" {
				require.NoError(t, err, "a tab whose navigation was stopped says what it shows")
			}
			if err == nil {
				assert.Equal(t, []string{allowedHost}, hosts)
			}
			_, err = b.Drawn(within(t), "gone")
			assert.Error(t, err)
		})
	}
}

// The frames in a page are shown with it, those another process draws among them.
func TestDrawn_NamesTheFramesOfAPage(t *testing.T) {
	_, b := driven(t)
	tab, err := b.Open(within(t), "http://"+allowedHost+"/framed")
	require.NoError(t, err)

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		hosts, err := b.Drawn(within(t), tab.ID)
		assert.NoError(c, err)
		assert.ElementsMatch(c, []string{allowedHost, allowedHost, otherHost}, hosts)
	}, 30*time.Second, 100*time.Millisecond)
}
