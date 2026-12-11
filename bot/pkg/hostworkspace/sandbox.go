package hostworkspace

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// The paths inside a workspace that its sandbox lays out.
const (
	// guestHelperPath is where the guest helper is, read-only.
	guestHelperPath = "/.garam/guest"
	// egressMount is where the folder of the egress proxy's socket is, read-only.
	egressMount = "/run/garam-sandbox"
	// egressSocketName is the proxy's socket in that folder.
	egressSocketName = "egress.sock"
	// homePath is the workspace's HOME, on its folder, so that it outlives a stop.
	homePath = v1alpha1.DataPath + "/.home"
	// configPath is the harness's own configuration folder, on its folder: the login store stays
	// read-only (ADR 0058 decision 4).
	configPath = v1alpha1.DataPath + "/.claude"
	// agentRunDir is the folder the agent interface's token file is written to (api/agent), the
	// workspace's alone.
	agentRunDir = "/run/garam-bot"
	// workspacePath is the PATH a workspace starts with.
	workspacePath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

// systemPaths are the host's paths a workspace sees read-only, or as the links they are.
var systemPaths = []string{"/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32", "/etc", "/opt"}

// layout is the host's folders of one run of a workspace.
type layout struct {
	data    string // at DataPath
	tmp     string // at /tmp, empty at each start
	run     string // at /run, empty at each start
	egress  string // the egress proxy's socket folder, empty when the workspace sends nothing out
	control string // the helper's socket
}

func (p *Provider) layout(name v1alpha1.Name, egress bool) layout {
	dir := p.cfg.dir(name)
	l := layout{
		data:    filepath.Join(dir, "data"),
		tmp:     filepath.Join(dir, "scratch", "tmp"),
		run:     filepath.Join(dir, "scratch", "run"),
		control: p.cfg.controlSocket(name),
	}
	if egress {
		l.egress = p.cfg.egressDir(name)
	}

	return l
}

// sendsOut reports whether a workspace of spec may send anything out: it has egress rules, or the
// place gives a rule-less workspace the public network (NET-1), or the place is in developer mode,
// where it sends anywhere.
func (p *Provider) sendsOut(spec v1alpha1.Spec) bool {
	return p.cfg.Unsandboxed || len(spec.Egress) > 0 || p.cfg.PublicNetwork
}

// env is the workspace's whole environment, built from nothing: none of the provider's own reaches
// it, so no agent socket, session bus or display of the host's is named there (ADR 0220).
func (p *Provider) env(spec v1alpha1.Spec, egress bool) map[string]string {
	env := map[string]string{
		"PATH":   workspacePath,
		"HOME":   homePath,
		"TMPDIR": "/tmp",
		"LANG":   "C.UTF-8",
	}
	if p.cfg.LoginDir != "" {
		env["CLAUDE_CONFIG_DIR"] = configPath
		env["CLAUDE_CODE_OAUTH_TOKEN_FILE"] = LoginPath + "/oauth-token"
	}
	maps.Copy(env, p.cfg.Env)
	maps.Copy(env, spec.Env)
	if egress {
		proxy := "http://127.0.0.1:" + strconv.Itoa(guest.ProxyPort)
		for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
			env[k] = proxy
		}
		for _, k := range []string{"NO_PROXY", "no_proxy"} {
			env[k] = "localhost,127.0.0.1,::1"
		}
	}

	return env
}

// args is the sandbox's command line: the outer stage, which makes the network namespace, the
// helper's net stage, and the inner stage, which makes everything else and runs the helper's serve
// stage with the entrypoint.
func (p *Provider) args(name v1alpha1.Name, spec v1alpha1.Spec, l layout) []string {
	outer := []string{
		p.bwrap,
		"--unshare-user", "--unshare-net", "--uid", "0", "--gid", "0", "--cap-add", "ALL",
		"--die-with-parent", "--bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
		"--", p.cfg.Helper,
	}
	outer = append(outer, p.cfg.HelperArgs...)
	outer = append(outer, "net", "--", p.bwrap)

	inner := []string{
		"--unshare-user", "--uid", strconv.Itoa(os.Getuid()), "--gid", strconv.Itoa(os.Getgid()),
		"--die-with-parent", "--clearenv",
	}
	env := p.env(spec, l.egress != "")
	for _, k := range slices.Sorted(maps.Keys(env)) {
		inner = append(inner, "--setenv", k, env[k])
	}
	if p.cfg.Unsandboxed {
		inner = append(inner, p.unsandboxedMounts(l)...)
	} else {
		inner = append(inner,
			"--unshare-pid", "--unshare-ipc", "--unshare-uts", "--unshare-cgroup-try",
			"--new-session", "--cap-drop", "ALL", "--hostname", string(name),
		)
		inner = append(inner, systemMounts()...)
		inner = append(inner,
			"--dev", "/dev", "--proc", "/proc",
			"--bind", l.data, v1alpha1.DataPath,
			"--bind", l.tmp, "/tmp",
			"--bind", l.run, "/run",
		)
	}
	if l.egress != "" {
		inner = append(inner, "--ro-bind", l.egress, egressMount)
	}
	// Each socket directory is bound as it stands, so a socket its caller makes again is reached
	// (SOCK-1).
	for _, d := range spec.SocketDirs {
		inner = append(inner, "--ro-bind", d.Host, d.Path)
	}
	if p.cfg.LoginDir != "" {
		inner = append(inner, "--ro-bind", p.cfg.LoginDir, LoginPath)
	}
	for _, path := range p.cfg.ReadOnly {
		inner = append(inner, "--ro-bind", path, path)
	}
	inner = append(inner, "--ro-bind", p.cfg.Helper, guestHelperPath, "--chdir", v1alpha1.DataPath, "--", guestHelperPath)
	inner = append(inner, p.cfg.HelperArgs...)
	inner = append(inner, "serve", "--writable", v1alpha1.DataPath, "--writable", "/tmp", "--writable", "/run")
	if p.noLandlock || p.cfg.Unsandboxed {
		inner = append(inner, "--landlock=false")
	}
	if l.egress != "" {
		inner = append(inner, "--egress", egressMount+"/"+egressSocketName)
	}
	for _, d := range spec.SocketDirs {
		inner = append(inner, "--socket-dir", d.Path)
	}
	inner = append(inner, "--")
	inner = append(inner, p.cfg.Entrypoint...)

	return append(outer, inner...)
}

// unsandboxedMounts lays developer mode's files out: the host's as they are, devices and all, with
// the workspace's folder, /tmp and /run laid over them. The host's root and /run are not writable to
// its account, so each is a fresh folder with every one of the host's entries bound back in beside
// the workspace's own.
func (p *Provider) unsandboxedMounts(l layout) []string {
	out := hostEntries("/", v1alpha1.DataPath, "/tmp", "/run")
	out = append(out,
		"--bind", l.data, v1alpha1.DataPath,
		"--bind", l.tmp, "/tmp",
		"--bind", l.run, "/run",
	)

	return append(out, hostEntries("/run", agentRunDir, egressMount)...)
}

// hostEntries binds each entry of the host's folder dir at the same path, as it is, devices too,
// and makes each link the same link, leaving out the paths in except.
func hostEntries(dir string, except ...string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if slices.Contains(except, path) {
			continue
		}
		if e.Type()&os.ModeSymlink != 0 {
			if target, err := os.Readlink(path); err == nil {
				out = append(out, "--symlink", target, path)
			}
			continue
		}
		out = append(out, "--dev-bind", path, path)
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
