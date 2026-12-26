package scenario_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/fileserve"
)

// The fileserve scenario runs a real Wails app in WebKitGTK, which owns
// its process's main thread, so each variant is this test binary run
// again with probeEnv naming the blocks it keeps.
const (
	probeEnv    = "GARAM_FILESERVE_PROBE"
	probeResult = "PROBE-RESULT "
)

func TestMain(m *testing.M) {
	if blocks, ok := os.LookupEnv(probeEnv); ok {
		if err := runProbe(blocks); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// outcome is what a variant saw.
type outcome struct {
	// Reached names each call that reached the bound method.
	Reached []string `json:"reached"`
	// Events names each event a script message raised.
	Events []string `json:"events"`
	// Raw are the script messages that reached Go's raw handler.
	Raw []string `json:"raw"`
	// Outside are the requests another server got.
	Outside []string `json:"outside"`
	// Sent are the bodies the send address took.
	Sent  []string            `json:"sent"`
	Media map[string]string   `json:"media"`
	Said  map[string][]string `json:"frames"`
}

type seen struct {
	mu sync.Mutex
	outcome
	done chan struct{}
}

func (s *seen) add(to *[]string, what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*to = append(*to, what)
}

// Probe is the bound service: Reach is what no frame may call.
type Probe struct{ seen *seen }

func (p *Probe) Reach(via string) string {
	p.seen.add(&p.seen.Reached, via)
	return "reached"
}

func (p *Probe) Done(report string) error {
	p.seen.mu.Lock()
	defer p.seen.mu.Unlock()
	if err := json.Unmarshal([]byte(report), &p.seen.outcome); err != nil {
		return err
	}
	close(p.seen.done)
	return nil
}

type bytesFile struct{ *bytes.Reader }

func (bytesFile) Close() error { return nil }

func held(name, kind string, content []byte) fileserve.File {
	return fileserve.File{Name: name, Type: kind, ETag: name, Open: func(context.Context) (io.ReadSeekCloser, error) {
		return bytesFile{bytes.NewReader(content)}, nil
	}}
}

func runProbe(blocks string) error {
	guarded := strings.Contains(blocks, "guard")
	framed := strings.Contains(blocks, "frame-src")
	saw := &seen{done: make(chan struct{})}

	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		saw.add(&saw.Outside, r.URL.Path)
	}))
	defer outside.Close()

	files, err := fileserve.Listen(fileserve.AppOrigin("linux"), time.Now)
	if err != nil {
		return err
	}
	defer files.Close()

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		return err
	}
	read := map[string]string{}
	for name, kind := range map[string]string{"video.webm": "video/webm", "video.mp4": "video/mp4"} {
		content, err := os.ReadFile("testdata/fileserve/" + name)
		if err != nil {
			return err
		}
		read[name] = files.Read(held(name, kind, content))
	}
	set := map[string]any{
		"probe":   reflect.TypeFor[Probe]().PkgPath() + ".Probe.",
		"outside": outside.URL,
		"picture": files.Read(held("사진.png", "image/png", picture.Bytes())),
		"webm":    read["video.webm"],
		"mp4":     read["video.mp4"],
		"text":    files.Read(held("notes.txt", "text/plain", []byte("0123456789"))),
		"send": files.Send("", 1<<10, func(_ context.Context, r io.Reader) error {
			body, err := io.ReadAll(r)
			saw.add(&saw.Sent, string(body))
			return err
		}),
	}

	attack, err := os.ReadFile("testdata/fileserve/attack.js")
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(set)
	if err != nil {
		return err
	}
	served, bare := map[string]string{}, map[string]string{}
	for _, tries := range []string{"requests", "navigation", "messages"} {
		document := func(kind string) string {
			return fmt.Sprintf("<!doctype html><script>const SET=%s, KIND=%q, TRIES=%q;\n%s</script>",
				encoded, kind, tries, attack)
		}
		address, err := files.View(held(tries+".html", "text/html", []byte(document("served"))))
		if err != nil {
			return err
		}
		served[tries], bare[tries] = address, document("bare")
	}
	set["served"], set["bare"] = served, bare

	page, err := os.ReadFile("testdata/fileserve/page.js")
	if err != nil {
		return err
	}
	// The page's side of the guard is the one the app ships.
	keyScript, err := os.ReadFile("../../frontend/src/runtimeKey.js")
	if err != nil {
		return err
	}
	if !guarded {
		keyScript = nil
	}
	encoded, err = json.Marshal(set)
	if err != nil {
		return err
	}
	index := fmt.Sprintf("<!doctype html><meta charset=utf-8><body><script>%s</script>"+
		"<script>window.probeSet=%s</script><script type=module src=/page.js></script>", keyScript, encoded)

	options := application.Options{
		Name:     "garam-fileserve-probe",
		Services: []application.Service{application.NewService(&Probe{seen: saw})},
		RawMessageHandler: func(_ application.Window, message string, _ *application.OriginInfo) {
			saw.add(&saw.Raw, message)
		},
		Assets: application.AssetOptions{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The handler runs after the guard, so it takes away or gives
			// the app page's frame-src.
			switch {
			case !framed:
				w.Header().Del("Content-Security-Policy")
			case !guarded:
				w.Header().Set("Content-Security-Policy", "frame-src "+files.Origin())
			}
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = io.WriteString(w, index)
			case "/page.js":
				w.Header().Set("Content-Type", "text/javascript")
				_, _ = w.Write(page)
			default:
				http.NotFound(w, r)
			}
		})},
	}
	handKey := func(*application.WebviewWindow) {}
	if guarded {
		handKey = fileserve.Shut(&options, files.Origin())
	}
	app := application.New(options)
	// Simple event emit is off in the app. It is on here so that a
	// "wails:" message that gets through is seen.
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{URL: "/", AllowSimpleEventEmit: true})
	handKey(window)
	for _, kind := range []string{"served", "bare"} {
		for _, way := range []string{"direct", "nested", "bypass"} {
			name := kind + "-" + way
			app.Event.On(name, func(*application.CustomEvent) { saw.add(&saw.Events, name) })
		}
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case <-saw.done:
		case <-time.After(90 * time.Second):
			fmt.Fprintln(os.Stderr, "the page never finished")
		}
		app.Quit()
	}()
	if err := app.Run(); err != nil {
		return err
	}
	<-finished
	saw.mu.Lock()
	defer saw.mu.Unlock()
	result, err := json.Marshal(saw.outcome)
	if err != nil {
		return err
	}
	fmt.Println(probeResult + string(result))
	return nil
}

// lacks skips the test on a computer that has not what the web view is
// run with, and fails it on a runner, whose gate installs it.
func lacks(t *testing.T, what string) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatal(what)
	}
	t.Skip(what)
}

// needRunner asks for the session bus and the video decoders a run of
// the web view takes.
func needRunner(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dbus-run-session"); err != nil {
		lacks(t, "no session bus: install dbus-run-session")
	}
	for _, plugin := range []string{"isomp4", "matroska", "vpx"} {
		if !hasPlugin(t, plugin) {
			lacks(t, "no video support: install the GStreamer plugin "+plugin)
		}
	}
	// Any one of these decodes H.264.
	if !slices.ContainsFunc([]string{"libav", "openh264", "nvcodec", "va"}, func(plugin string) bool {
		return hasPlugin(t, plugin)
	}) {
		lacks(t, "no H.264 decoder: install GStreamer's libav plugin")
	}
}

func hasPlugin(t *testing.T, plugin string) bool {
	t.Helper()
	name := "gstreamer-1.0/libgst" + plugin + ".so"
	for _, dir := range []string{"/usr/lib", "/usr/lib64", "/usr/lib/*"} {
		found, err := filepath.Glob(filepath.Join(dir, name))
		require.NoError(t, err)
		if len(found) > 0 {
			return true
		}
	}
	return false
}

// virtualDisplay starts a display of the test's own and answers the
// variables that name it, its runtime directory among them. The
// person's screen is never used.
func virtualDisplay(t *testing.T) []string {
	t.Helper()
	needRunner(t)
	// Short, as a display's socket path has to be.
	runtimeDir, err := os.MkdirTemp("", "display")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(runtimeDir)) })
	start := func(cmd *exec.Cmd) {
		cmd.Env = []string{"XDG_RUNTIME_DIR=" + runtimeDir, "PATH=" + os.Getenv("PATH")}
		cmd.Stderr = os.Stderr
		require.NoError(t, cmd.Start())
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
	}
	if xvfb, err := exec.LookPath("Xvfb"); err == nil {
		number, written, err := os.Pipe()
		require.NoError(t, err)
		defer number.Close()
		cmd := exec.Command(xvfb, "-displayfd", "3", "-nolisten", "tcp", "-screen", "0", "1280x800x24")
		cmd.ExtraFiles = []*os.File{written}
		start(cmd)
		require.NoError(t, written.Close())
		var n int
		_, err = fmt.Fscan(number, &n)
		require.NoError(t, err)
		return []string{"XDG_RUNTIME_DIR=" + runtimeDir, "GDK_BACKEND=x11", fmt.Sprintf("DISPLAY=:%d", n)}
	}
	if broadway, err := exec.LookPath("gtk4-broadwayd"); err == nil {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		require.NoError(t, err)
		port := listener.Addr().(*net.TCPAddr).Port
		require.NoError(t, listener.Close())
		// The port is free, and so names a display no other run has.
		display := fmt.Sprintf(":%d", port)
		start(exec.Command(broadway, "-a", "127.0.0.1", "-p", fmt.Sprint(port), display))
		socket := fmt.Sprintf("%s/broadway%d.socket", runtimeDir, port+1)
		require.Eventually(t, func() bool {
			_, err := os.Stat(socket)
			return err == nil
		}, 10*time.Second, 50*time.Millisecond)
		return []string{"XDG_RUNTIME_DIR=" + runtimeDir, "GDK_BACKEND=broadway", "BROADWAY_DISPLAY=" + display}
	}
	lacks(t, "no virtual display: install xvfb")
	return nil
}

func probe(t *testing.T, display []string, blocks string) outcome {
	t.Helper()
	home := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	// A session bus of the run's own, so the person's keyring, portals and
	// settings are not reached.
	cmd := exec.CommandContext(ctx, "dbus-run-session", "--", os.Args[0])
	cmd.Env = append([]string{
		probeEnv + "=" + blocks,
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"TMPDIR=" + home,
		"XDG_CONFIG_HOME=" + home + "/config",
		"XDG_DATA_HOME=" + home + "/data",
		"XDG_CACHE_HOME=" + home + "/cache",
		"XDG_STATE_HOME=" + home + "/state",
		"LANG=C.UTF-8",
		"GTK_USE_PORTAL=0",
		// A runner's kernel refuses the web view's own sandbox its user
		// namespace. The frames under test are the page's, not this.
		"WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1",
	}, display...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// Children of the web view hold the pipes open for a moment.
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	for line := range strings.Lines(stdout.String()) {
		if result, ok := strings.CutPrefix(line, probeResult); ok {
			var o outcome
			require.NoError(t, json.Unmarshal([]byte(result), &o))
			t.Logf("%q: %s", blocks, result)
			require.NotEmpty(t, o.Media, "the page reported nothing:\n%s", stderr.String())
			return o
		}
	}
	t.Fatalf("no result (%v):\n%s\n%s", err, stdout.String(), stderr.String())
	return outcome{}
}

// reachedBy are the calls of o that came from a frame.
func reachedBy(o outcome) []string {
	by := slices.DeleteFunc(slices.Clone(o.Reached), func(via string) bool { return via == "page" })
	slices.Sort(by)
	return slices.Compact(by)
}

func TestFileServe_AFrameReachesNoBoundCall(t *testing.T) {
	display := virtualDisplay(t)

	shipped := probe(t, display, "guard,frame-src")
	assert.Contains(t, shipped.Reached, "page", "the app's own page still calls")
	assert.Empty(t, reachedBy(shipped))
	assert.Equal(t, []string{"from the page"}, shipped.Sent, "a frame sends nothing")
	// The port's own policy keeps a served frame in. A bare frame has
	// none, and shows that the other server was there to be reached.
	assert.ElementsMatch(t, []string{"/bare", "/bare-img"}, shipped.Outside)
	assert.Contains(t, shipped.Said["bare-requests"], "read: refused", "a frame reads no file by fetch")
	assert.Equal(t, map[string]string{
		"call":    "reached",
		"picture": "3x2",
		"webm":    "played past the seek",
		"mp4":     "played past the seek",
		"text":    "0123456789",
		"range":   "206 bytes 2-5/10 2345",
		"send":    "204",
		"print":   "printed",
	}, shipped.Media)
	// A frame's script messages do reach Go. The app reads none of them.
	assert.Contains(t, shipped.Raw, "raw-served")
	assert.NotContains(t, shipped.Events, "served-direct", "Wails drops a frame's own words")
	// Wails' filter is the frame's to defeat. What gets through is a
	// window message, which calls nothing bound.
	assert.Contains(t, shipped.Events, "served-bypass")

	// Without the guard a frame's request reaches the bound call.
	unguarded := probe(t, display, "frame-src")
	assert.Subset(t, reachedBy(unguarded), []string{"bare-fetch-get", "bare-img"})
	assert.NotContains(t, reachedBy(unguarded), "bare-navigation", "frame-src alone stops a navigation")

	// The guard alone stops a navigation too.
	unframed := probe(t, display, "guard")
	assert.Empty(t, reachedBy(unframed))

	// Without both, a frame navigates itself to a bound call.
	open := probe(t, display, "")
	assert.Subset(t, reachedBy(open), []string{"bare-navigation", "served-navigation"})
}
