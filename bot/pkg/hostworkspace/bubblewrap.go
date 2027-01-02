package hostworkspace

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// Check reports why this host cannot run the host sandbox with the bubblewrap program bwrap, looked
// up on PATH, or "bwrap" where it is empty: a host other than Linux, the root account, or no such
// program. New and NewSandbox refuse what it refuses.
func Check(bwrap string) error {
	if err := checkHost(); err != nil {
		return err
	}
	_, err := lookBwrap(bwrap)

	return err
}

// checkHost refuses a host other than Linux, and the root account: a sandbox runs as the account
// that starts it, mapped back in its own user namespace, and the harness refuses to run unattended as
// root; the packaged daemon runs as the system account garam-bot.
func checkHost() error {
	if err := supported(); err != nil {
		return err
	}
	if os.Getuid() == 0 {
		return errors.New("hostworkspace: the host sandbox does not run as root")
	}

	return nil
}

func lookBwrap(bwrap string) (string, error) {
	if bwrap == "" {
		bwrap = "bwrap"
	}
	path, err := exec.LookPath(bwrap)
	if err != nil {
		return "", fmt.Errorf("hostworkspace: bubblewrap: %w", err)
	}

	return path, nil
}

// bubblewrap builds every sandbox of the host sandbox, a workspace's and Sandbox.Check's alike, so
// that what bounds them is written once: an outer bubblewrap for a network namespace with nothing
// but loopback, which runs the helper's net stage, and an inner one for the rest, which runs the
// helper's serve or run stage with the sandbox's command.
type bubblewrap struct {
	// path is the bubblewrap program and helper the guest helper's, both absolute; helperArgs come
	// before a stage's name.
	path       string
	helper     string
	helperArgs []string
	// before is set where the helper is of a version before this program's (release).
	before bool
}

// preflight is what New checks before it runs anything: the host (checkHost), a runtime folder that
// is absolute and whose longest socket path under it, socket, fits a socket's, and bubblewrap and
// the helper (findBubblewrap).
func preflight(runtimeDir, socket, bwrap, helper string, helperArgs []string) (bubblewrap, error) {
	if err := checkHost(); err != nil {
		return bubblewrap{}, err
	}
	if !filepath.IsAbs(runtimeDir) {
		return bubblewrap{}, fmt.Errorf("hostworkspace: the runtime folder %q is not an absolute path", runtimeDir)
	}
	if len(socket) > maxSocketPath {
		return bubblewrap{}, fmt.Errorf("hostworkspace: the runtime folder %q is too long for a socket's path", runtimeDir)
	}

	return findBubblewrap(bwrap, helper, helperArgs)
}

// findBubblewrap is where bubblewrap and the helper are, the running program where helper is empty.
func findBubblewrap(bwrap, helper string, helperArgs []string) (bubblewrap, error) {
	path, err := lookBwrap(bwrap)
	if err != nil {
		return bubblewrap{}, err
	}
	if helper == "" {
		if helper, err = os.Executable(); err != nil {
			return bubblewrap{}, fmt.Errorf("hostworkspace: the helper: %w", err)
		}
	}
	if helper, err = filepath.Abs(helper); err != nil {
		return bubblewrap{}, fmt.Errorf("hostworkspace: the helper: %w", err)
	}

	return bubblewrap{path: path, helper: helper, helperArgs: helperArgs}, nil
}

// sandboxSpec is what one sandbox has that another does not.
type sandboxSpec struct {
	// err is why the sandbox cannot be made as the spec asks, such as an account folder that is gone.
	err error
	// hostname is its host name.
	hostname string
	// home is its HOME, and env is laid over the environment it starts with, in order.
	home string
	env  []map[string]string
	// egressDir is the host folder of its egress proxy's socket, empty where it sends nothing out.
	egressDir string
	// folders lay its own folders, /tmp and /run among them, over the host's system paths.
	folders []string
	// binds are laid over everything else, after the egress proxy's folder.
	binds []string
	// login is the host's login folder it shows at loginMount, empty for none. Every workspace of the
	// account writes there, so no link in it is followed.
	login string
	// workdir is the folder its command starts in, and stage the helper's stage, serve or run, with
	// the stage's own flags; writable are the folders Landlock lets it write under.
	workdir  string
	stage    []string
	writable []string
	// argv is the command the stage runs.
	argv []string
	// programs are the host files of the fetched programs it is given (Config.Fetched).
	programs map[string]string
	// shell shows the helper at guest.ShellPath too, where it moves each
	// command to a group of its own, and as guest.BigName.
	shell bool
	// inherit are the descriptors from 3 up the stage is handed, where the sandbox is run once.
	inherit []*os.File
	// noLandlock leaves Landlock off.
	noLandlock bool
	// keyCalls leaves the kernel's key calls (add_key, request_key, keyctl) open.
	keyCalls bool
	// placeholders are the host paths bubblewrap makes as the mount points of the missing
	// configuration entries, removed once the sandbox has ended (removePlaceholders).
	placeholders []string
	// loginHosts are the engine's own sign-in and model hosts its egress proxy lets through.
	loginHosts []string
	// trust names the file of trusted roots in its egress proxy's folder to its tools, where it
	// reaches the PC's egress gateway (trustBundleName).
	trust bool
	// unsandboxed is a run whose Bot's isolation is off: no namespace but the user's, the mounts' and,
	// for a helper of a version before, the network's, and folders are its files whole, the system paths
	// not laid out beneath them.
	unsandboxed bool
	// hostNetwork has the sandbox share the PC's network, loopback among it: the run of a Bot whose
	// isolation is off.
	hostNetwork bool
}

// environment is a sandbox's whole environment, built from nothing: none of its caller's own reaches it,
// so no agent socket, session bus or display of the host's is named there (ADR 0220).
func (s sandboxSpec) environment() map[string]string {
	env := map[string]string{
		"PATH":   workspacePath,
		"HOME":   s.home,
		"TMPDIR": "/tmp",
		"LANG":   "C.UTF-8",
	}
	for _, layer := range s.env {
		maps.Copy(env, layer)
	}
	if s.egressDir != "" {
		proxy := "http://127.0.0.1:" + strconv.Itoa(guest.ProxyPort)
		for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
			env[k] = proxy
		}
		for _, k := range []string{"NO_PROXY", "no_proxy"} {
			env[k] = "localhost,127.0.0.1,::1"
		}
		if s.trust {
			for _, k := range trustVariables {
				env[k] = egressMount + "/" + trustBundleName
			}
		}
	}

	return env
}

// args is the sandbox's command line.
func (b bubblewrap) args(s sandboxSpec) []string {
	outer, options, stage := b.parts(s)

	return slices.Concat(outer, options, stage)
}

// unseen is the sandbox's command line with the inner bubblewrap's options left out, and those, which it
// reads at the descriptor fd: the command line shows none of the environment.
func (b bubblewrap) unseen(s sandboxSpec, fd int) (argv, options []string) {
	outer, options, stage := b.parts(s)

	return slices.Concat(outer, []string{"--args", strconv.Itoa(fd)}, stage), options
}

// parts are the sandbox's command line: the outer bubblewrap's up to the inner one's name, the inner one's
// options, and the helper's stage it runs.
func (b bubblewrap) parts(s sandboxSpec) (outer, inner, stage []string) {
	// A helper of a version before has its network of its own, as it was made.
	shared := s.hostNetwork && !b.before
	outer = []string{b.path, "--unshare-user"}
	if !shared {
		outer = append(outer, "--unshare-net")
	}
	outer = append(outer,
		"--uid", "0", "--gid", "0", "--cap-add", "ALL",
		"--die-with-parent", "--bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
		"--", b.helper,
	)
	outer = append(outer, b.helperArgs...)
	outer = append(outer, "net")
	if shared {
		outer = append(outer, "--host-network")
	}
	if s.login != "" {
		outer = append(outer, "--no-links", s.login)
	}
	if s.keyCalls && !b.before {
		outer = append(outer, "--key-calls")
	}
	outer = append(outer, "--", b.path)

	inner = []string{
		"--unshare-user", "--uid", strconv.Itoa(os.Getuid()), "--gid", strconv.Itoa(os.Getgid()),
		"--die-with-parent", "--clearenv",
	}
	if !s.unsandboxed {
		inner = append(inner,
			"--unshare-pid", "--unshare-ipc", "--unshare-uts", "--unshare-cgroup-try",
			"--new-session", "--cap-drop", "ALL", "--hostname", s.hostname,
		)
	}
	env := s.environment()
	for _, k := range slices.Sorted(maps.Keys(env)) {
		inner = append(inner, "--setenv", k, env[k])
	}
	// After the workspace's own, so that no spec says it of a run whose processes are the computer's.
	if s.unsandboxed {
		inner = append(inner, "--unsetenv", ownProcessesVariable)
	} else {
		inner = append(inner, "--setenv", ownProcessesVariable, "1")
		inner = append(inner, systemMounts()...)
		inner = append(inner, "--dev", "/dev", "--proc", "/proc")
		inner = append(inner, hiddenKeys()...)
	}
	inner = append(inner, s.folders...)
	if s.egressDir != "" {
		inner = append(inner, "--ro-bind", s.egressDir, egressMount)
	}
	if s.login != "" {
		inner = append(inner, "--bind", s.login, loginMount)
	}
	inner = append(inner, s.binds...)
	inner = append(inner, "--ro-bind", b.helper, guestHelperPath)
	if s.shell {
		inner = append(inner, "--ro-bind", b.helper, guest.ShellPath,
			"--ro-bind", b.helper, guest.BigDir+"/"+guest.BigName)
	}
	inner = append(inner, "--chdir", s.workdir)
	stage = slices.Concat([]string{"--", guestHelperPath}, b.helperArgs, s.stage)
	// A helper of a version before is given no socket: its adapter serves at the port, as it did.
	if len(s.stage) > 0 && s.stage[0] == "serve" && !b.before {
		stage = append(stage, "--agent-socket", agentSocket)
	}
	for _, path := range s.writable {
		stage = append(stage, "--writable", path)
	}
	if s.login != "" {
		stage = append(stage, "--no-links", loginMount)
	}
	if s.noLandlock {
		stage = append(stage, "--landlock=false")
	}
	if s.egressDir != "" {
		stage = append(stage, "--egress", egressMount+"/"+egressSocketName)
		// A network of the sandbox's own holds no other account's program, so only a shared one asks.
		if shared && len(s.stage) > 0 && s.stage[0] == "serve" {
			stage = append(stage, "--proxy-word")
		}
	}
	stage = append(stage, "--")
	stage = append(stage, s.argv...)

	return outer, inner, stage
}

// ownProcessesVariable tells an adapter that the processes it sees are the sandbox's alone and end with
// it. The adapters spell it for themselves.
const ownProcessesVariable = "GARAM_BOT_OWN_PROCESSES"

// agentSocket is where a workspace's adapter serves interface 2, under the workspace's own /run: a
// socket its account alone opens, where the network's port would be open to whatever shares it.
const agentSocket = "/run/garam-bot/agent/adapter.sock"

// keyLists are the kernel's lists of keys, which a kernel without the key service lacks.
var keyLists = []string{"/proc/keys", "/proc/key-users"}

// hiddenKeys lays an unreadable file over each of the kernel's lists of keys.
func hiddenKeys() []string {
	var out []string
	for _, path := range keyLists {
		if _, err := os.Lstat(path); err == nil {
			out = append(out, "--ro-bind", "/dev/null", path)
		}
	}

	return out
}

// systemMounts binds the host's system paths read-only, and makes each that is a link, such as
// /bin on a merged /usr, the same link.
func systemMounts() []string {
	var out []string
	for _, path := range systemPaths {
		info, err := os.Lstat(path)
		switch {
		case err != nil:
			continue
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err == nil {
				out = append(out, "--symlink", target, path)
			}
		case info.IsDir():
			out = append(out, "--ro-bind", path, path)
		}
	}

	return out
}
