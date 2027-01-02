package hostworkspace

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/internal/enginetest"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// TestMain lets the test binary be the sandbox's guest helper, as garam-bot is in a place, and a
// workspace's client of the egress proxy.
func TestMain(m *testing.M) {
	if code, ok := guest.Named(os.Args[0], os.Args[1:], os.Stderr); ok {
		os.Exit(code)
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "sandbox-guest":
			os.Exit(guest.Main(os.Args[2:], os.Stderr))
		case "workspace-runner":
			os.Exit(RunnerMain(os.Args[2:], os.Stderr))
		case "earlier-browser-runner":
			os.Exit(earlierBrowserRunner(os.Args[2], runnerBrowser{}))
		case "screenless-browser-runner":
			os.Exit(earlierBrowserRunner(os.Args[2], runnerBrowser{Turns: "/turns"}))
		case "test-runner":
			os.Exit(testRunner(os.Args[2]))
		case "adapter":
			os.Exit(testAdapter())
		case "follow-links":
			os.Exit(followLinks(os.Args[2:]))
		case "egress-connect":
			os.Exit(egressConnect(os.Args[2]))
		case "egress-get":
			os.Exit(egressGet(os.Args[2]))
		case "count-signals":
			os.Exit(countSignals(os.Args[2]))
		case "end-me":
			os.Exit(endMe(os.Args[2]))
		case "join-me":
			os.Exit(joinMe(os.Args[2]))
		case "move-me":
			os.Exit(moveMe(os.Args[2]))
		case "unix-connect":
			os.Exit(unixConnect(os.Args[2]))
		case "runner-unit-calls":
			os.Exit(socketCallsAndSandboxed())
		case "socket-calls":
			os.Exit(socketCalls())
		case "filter-calls":
			os.Exit(filterCalls())
		case "key-calls":
			os.Exit(keyCalls())
		case "stand-in-runner":
			os.Exit(standInRunner(os.Args[2], os.Args[3]))
		case "hold-session":
			os.Exit(holdSession(os.Args[2:]))
		case "session-keys", "--seccomp":
			os.Exit(sessionKeys())
		}
	}
	code := enginetest.Run(m, "GARAM_BOT_CLAUDE", "GARAM_BOT_CODEX", "OPENCODE_1", "OPENCODE_2")
	// The image is one for every test, so no test's cleanup is the place to remove it.
	if imageMade != "" {
		if err := os.RemoveAll(imageMade); err != nil {
			fmt.Fprintln(os.Stderr, "remove the conformance image:", err)
		}
	}
	os.Exit(code)
}

// followLinks is a bubblewrap that drops the flag of a login folder's mount, as a kernel older than
// Linux 5.10 has none: args are the real one and its arguments.
func followLinks(args []string) int {
	// The outer of the two has no login folder's mount yet, and is given the inner one's arguments too.
	if i := slices.Index(args, loginMount); i > 0 && !slices.Contains(args, "--unshare-net") {
		if err := unix.Mount("", args[i-1], "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_NOSUID|unix.MS_NODEV, ""); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitFailed
		}
	}
	fmt.Fprintln(os.Stderr, syscall.Exec(args[0], args, os.Environ()))

	return exitFailed
}

// The exit codes of the egress clients: the proxy refused the destination, or something else failed.
const (
	exitRefused = 3
	exitFailed  = 1
)

// egressConnect opens a tunnel to address through the workspace's proxy, as HTTPS_PROXY names it,
// and exits 0 once a line sent through it comes back from the host's echo listener.
func egressConnect(address string) int {
	proxy, err := url.Parse(os.Getenv("HTTPS_PROXY"))
	if err != nil || proxy.Host == "" {
		fmt.Fprintln(os.Stderr, "no HTTPS_PROXY")
		return exitFailed
	}
	conn, err := net.DialTimeout("tcp", proxy.Host, 10*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFailed
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", address, address)
	reader := bufio.NewReader(conn)
	res, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFailed
	}
	if res.StatusCode == http.StatusForbidden {
		return exitRefused
	}
	if res.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, res.Status)
		return exitFailed
	}
	fmt.Fprint(conn, "through\n")
	line, err := reader.ReadString('\n')
	if err != nil || line != "through\n" {
		fmt.Fprintln(os.Stderr, "echo:", line, err)
		return exitFailed
	}

	return 0
}

// egressGet sends a plain HTTP request to rawURL through the workspace's proxy and exits 0 on a 200.
func egressGet(rawURL string) int {
	proxy, err := url.Parse(os.Getenv("HTTP_PROXY"))
	if err != nil || proxy.Host == "" {
		fmt.Fprintln(os.Stderr, "no HTTP_PROXY")
		return exitFailed
	}
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	res, err := client.Get(rawURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFailed
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	switch res.StatusCode {
	case http.StatusOK:
		return 0
	case http.StatusForbidden:
		return exitRefused
	}
	fmt.Fprintln(os.Stderr, res.Status)

	return exitFailed
}

// unixConnect exits 0 where a connection to the Unix socket at address opens, "@" naming an
// abstract one.
func unixConnect(address string) int {
	conn, err := net.DialTimeout("unix", address, 5*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFailed
	}
	conn.Close()

	return 0
}

// requireSandbox skips a test on a host that refuses bubblewrap its namespaces, unless
// GARAM_BOT_REQUIRE_USERNS says the host must admit them, as CI does.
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
	out, err := exec.Command(bwrap, "--unshare-user", "--unshare-net", "--ro-bind", "/", "/", "true").CombinedOutput()
	if err != nil {
		skip(fmt.Sprintf("this host refuses bubblewrap its namespaces: %v: %s", err, strings.TrimSpace(string(out))))
	}
}

var (
	imageOnce sync.Once
	imageDir  string
	imageErr  error
	// imageMade is the folder conformanceImage made, also where the build into it failed.
	imageMade string
)

// shortDir is a folder of the test's own under /tmp, removed with the test. A socket the sandbox or
// the suite binds in it stays inside a unix socket's 107 bytes, which a long TMPDIR (t.TempDir
// follows it) does not leave room for.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "hw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// conformanceImage builds the conformance image's command (internal/podworkspace/conformanceimage)
// into a folder of its own, linked as true, false, cat and connect, and answers the folder: the
// host's tools, as HOST-1 has the suite run them. HOSTWORKSPACE_TEST_IMAGE names such a folder
// already built, for a run where the test's account has no Go toolchain.
func conformanceImage(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("HOSTWORKSPACE_TEST_IMAGE"); dir != "" {
		return dir
	}
	imageOnce.Do(func() {
		dir, err := os.MkdirTemp("", "hostworkspace-image-")
		if err != nil {
			imageErr = err
			return
		}
		imageMade = dir
		goTool, err := exec.LookPath("go")
		if err != nil {
			imageErr = fmt.Errorf("no go tool to build the conformance image with: %w", err)
			return
		}
		image := filepath.Join(dir, "conformanceimage")
		build := exec.Command(goTool, "build", "-o", image, "github.com/garamsh/garam/bot/internal/podworkspace/conformanceimage")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			imageErr = fmt.Errorf("build the conformance image: %w: %s", err, out)
			return
		}
		for _, link := range []string{"true", "false", "cat", "connect"} {
			if err := os.Symlink("conformanceimage", filepath.Join(dir, link)); err != nil {
				imageErr = err
				return
			}
		}
		imageDir = dir
	})
	if imageErr != nil {
		t.Fatal(imageErr)
	}

	return imageDir
}

// testConfig is a config whose workspaces run the conformance image's command as their entrypoint,
// with its folder first on PATH.
func testConfig(t *testing.T) Config {
	t.Helper()
	image := conformanceImage(t)
	root := shortDir(t)
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	return Config{
		Place:      "test",
		StateDir:   filepath.Join(root, "state"),
		RuntimeDir: filepath.Join(root, "run"),
		RunnersDir: filepath.Join(root, "runners"),
		Helper:     helper,
		HelperArgs: []string{"sandbox-guest"},
		RunnerArgs: []string{"workspace-runner"},
		Entrypoint: []string{filepath.Join(image, "conformanceimage")},
		ReadOnly:   []string{image},
		Env:        map[string]string{"PATH": image + ":" + workspacePath},
	}
}

func newTestProvider(t *testing.T, cfg Config) *Provider {
	t.Helper()
	p, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })

	return p
}

// reaching has p and its runners reach the outside by network. The runners are then this process's, since a
// function goes to no other.
func reaching(p *Provider, network hostnet.Net) {
	p.network = network
	inProcess(p, func(r *runner) { r.network = network })
}

// inProcess runs p's runners in this process, each as set makes it.
func inProcess(p *Provider, set func(*runner)) {
	p.spawn = func(_ []string, dir string) (runnerProcess, error) {
		r := newRunner(p.log)
		set(r)
		gone := make(chan struct{})
		ctx, end := context.WithCancel(context.Background())
		go func() {
			defer close(gone)
			_ = r.serve(ctx, dir)
		}()

		return runnerProcess{gone: gone, kill: func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.run != nil {
				r.run.kill()
			}
			end()
		}}, nil
	}
}
