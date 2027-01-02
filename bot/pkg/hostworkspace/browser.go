package hostworkspace

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// The paths inside a browser sandbox (bot ADR 0106 decision 4). The browser writes under its
// profile, its downloads and /tmp alone.
const (
	// browserProfilePath is the Bot's browser profile, a folder of the Bot's state the Bot's
	// workspace does not see.
	browserProfilePath = v1alpha1.DataPath + "/profile"
	// browserDownloadsPath is where the browser's downloads land.
	browserDownloadsPath = v1alpha1.DataPath + "/downloads"
	// browserBuildPath is where the pinned build's folder is, read-only.
	browserBuildPath = "/browser"
	// browserUmask leaves a file the browser makes without the execute bit, and without access for
	// anyone but its owner, so a download is data and not a program.
	browserUmask = "177"
	// browserPipeFDs is how many descriptors from 3 up the browser inherits: the pipe it reads
	// commands from, then the pipe it writes answers to (--remote-debugging-pipe).
	browserPipeFDs = 2
)

// browserHost is the grammar of a host a browser reaches, which is the grammar of a screen target's:
// a name in lower case with no port and no wildcard.
var browserHost = regexp.MustCompile(`^([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)*[a-z]([-a-z0-9]*[a-z0-9])?$`)

// BrowserSpec is one browser sandbox: the pinned build, the folders it writes and the hosts it
// reaches.
type BrowserSpec struct {
	// Executable is the absolute path of the pinned chrome-headless-shell. Its folder is bound
	// read-only into the sandbox whole, with the files it loads beside it.
	Executable string
	// Profile and Downloads are host folders that exist, apart from each other: the only places the
	// browser writes besides /tmp.
	Profile   string
	Downloads string
	// Hosts are the names the browser reaches, on port 80 and 443 and at public addresses alone. The
	// sandbox has no other way out, no secret, no sign-in host and no trusted root of its own.
	Hosts []string
	// Turns is the turn folder of the Bot the browser is of (TurnDir), which its connections to GitHub are held
	// to as a workspace's are. Empty holds them to none.
	Turns string
	// pcTold is egressRules.pcTold.
	pcTold bool
	// RuntimeDir is an absolute folder, short enough for a socket's path, where the sandbox's egress
	// socket is made for as long as it runs.
	RuntimeDir string
	// Log is where the browser's output and the helper's go, nowhere where nil.
	Log io.Writer

	// Network is how the egress proxy reaches the outside, the system's where zero. A test of what runs
	// over a browser gives it names that resolve to a server of its own; the type is of this module's
	// internal packages, so no code outside it makes one.
	Network hostnet.Net
}

func cleanAbsolute(what, path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return fmt.Errorf("hostworkspace: the browser's %s %q is not a clean absolute path below the root", what, path)
	}

	return nil
}

// check refuses a spec the sandbox cannot be built from.
func (s BrowserSpec) check() error {
	folders := []struct{ what, path string }{{"profile", s.Profile}, {"downloads", s.Downloads}, {"runtime folder", s.RuntimeDir}}
	for _, f := range append([]struct{ what, path string }{{"build", s.Executable}}, folders...) {
		if err := cleanAbsolute(f.what, f.path); err != nil {
			return err
		}
	}
	for _, f := range folders {
		if info, err := os.Stat(f.path); err != nil || !info.IsDir() {
			return fmt.Errorf("hostworkspace: the browser's %s %q is not a folder", f.what, f.path)
		}
	}
	if within(s.Profile, s.Downloads) || within(s.Downloads, s.Profile) {
		return errors.New("hostworkspace: the browser's profile and downloads folders hold each other")
	}
	// The build's folder is bound read-only into the sandbox whole, so a folder the browser writes, or
	// the one its egress socket is made in, may not lie in it, and the build may not lie in them.
	build := filepath.Dir(s.Executable)
	for _, f := range folders {
		if within(f.path, build) || within(build, f.path) {
			return fmt.Errorf("hostworkspace: the browser's %s %q and the build's folder %q hold each other", f.what, f.path, build)
		}
	}
	if info, err := os.Stat(s.Executable); err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return fmt.Errorf("hostworkspace: the browser build %q is not an executable file", s.Executable)
	}
	seen := map[string]bool{}
	for _, h := range s.Hosts {
		if !browserHost.MatchString(h) || len(h) > 253 {
			return fmt.Errorf("hostworkspace: the browser host %q is not a name in lower case with no port or wildcard", h)
		}
		if seen[h] {
			return fmt.Errorf("hostworkspace: the browser host %q is listed twice", h)
		}
		seen[h] = true
	}

	return nil
}

// browserArgs is the command line of the browser, for the sandbox's own paths. The browser's own
// sandbox is on: nothing here turns it off.
func browserArgs(executable string) []string {
	return []string{
		browserBuildPath + "/" + filepath.Base(executable),
		"--remote-debugging-pipe",
		"--disable-dev-shm-usage",
		// The browser's own background requests, such as its component updates, go nowhere: the
		// proxy reaches the target's hosts alone, and a refused request is noise in its log.
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-domain-reliability",
		"--proxy-server=http://127.0.0.1:" + strconv.Itoa(guest.ProxyPort),
		"--proxy-bypass-list=<-loopback>",
		"--user-data-dir=" + browserProfilePath,
		"--no-first-run",
		"about:blank",
	}
}

// browserSandbox is the sandbox of a browser spec running argv: built as a workspace's is, with the
// profile, the downloads folder and a private /tmp the only places it writes, the build bound
// read-only, and an egress socket of its own at the proxy port that reaches the spec's hosts alone.
// egressDir is the host folder of that socket.
func (s *Sandbox) browserSandbox(spec BrowserSpec, egressDir string, argv []string) sandboxSpec {
	return sandboxSpec{
		hostname:  "browser",
		home:      "/tmp",
		egressDir: egressDir,
		folders: []string{
			"--tmpfs", "/tmp",
			"--tmpfs", "/run",
			"--bind", spec.Profile, browserProfilePath,
			"--bind", spec.Downloads, browserDownloadsPath,
		},
		binds:   []string{"--ro-bind", filepath.Dir(spec.Executable), browserBuildPath},
		workdir: "/tmp",
		stage: []string{
			"run", "--workdir", "/tmp", "--umask", browserUmask,
			"--inherit-fds", strconv.Itoa(browserPipeFDs),
		},
		writable: []string{browserProfilePath, "/tmp", browserDownloadsPath},
		argv:     argv,
	}
}
