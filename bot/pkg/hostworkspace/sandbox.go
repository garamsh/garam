package hostworkspace

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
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

// sandbox is the workspace's sandbox: its folders, its socket directories, the login folder and
// the read-only paths bound in, and the helper's serve stage running the entrypoint.
func (p *Provider) sandbox(name v1alpha1.Name, spec v1alpha1.Spec, l layout) sandboxSpec {
	s := sandboxSpec{
		hostname:  string(name),
		home:      homePath,
		env:       []map[string]string{p.loginEnv(spec), p.cfg.Env, spec.Env},
		egressDir: l.egress,
		folders: []string{
			"--bind", l.data, v1alpha1.DataPath,
			"--bind", l.tmp, "/tmp",
			"--bind", l.run, "/run",
		},
		workdir:     v1alpha1.DataPath,
		stage:       []string{"serve"},
		writable:    []string{v1alpha1.DataPath, "/tmp", "/run"},
		argv:        p.entrypoint(spec),
		noLandlock:  p.noLandlock || p.cfg.Unsandboxed,
		unsandboxed: p.cfg.Unsandboxed,
	}
	if p.cfg.Unsandboxed {
		s.folders = p.unsandboxedMounts(l)
	}
	// Each socket directory is bound as it stands, so a socket its caller makes again is reached
	// (SOCK-1).
	for _, d := range spec.SocketDirs {
		s.binds = append(s.binds, "--ro-bind", d.Host, d.Path)
		s.stage = append(s.stage, "--socket-dir", d.Path)
	}
	if p.cfg.LoginDir != "" && p.engine(spec) == nil {
		if p.claudeAccounts() {
			s.binds = append(s.binds, "--ro-bind", p.claudeTokenDir(name), TokenPath)
		} else {
			s.binds = append(s.binds, "--ro-bind", p.cfg.LoginDir, LoginPath)
		}
	}
	for _, path := range p.cfg.ReadOnly {
		s.binds = append(s.binds, "--ro-bind", path, path)
	}

	return s
}

// loginEnv names the login folder's token and a configuration folder of the workspace's own where
// the place names a login folder, and nothing where it names none.
func (p *Provider) loginEnv(spec v1alpha1.Spec) map[string]string {
	if p.cfg.LoginDir == "" || p.engine(spec) != nil {
		return nil
	}

	token := LoginPath
	if p.claudeAccounts() {
		token = TokenPath
	}

	return map[string]string{
		"CLAUDE_CONFIG_DIR":            configPath,
		"CLAUDE_CODE_OAUTH_TOKEN_FILE": token + "/oauth-token",
	}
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

// engine is the other harness's adapter the spec names, nil for claude-code's.
func (p *Provider) engine(spec v1alpha1.Spec) *Engine {
	if e, ok := p.cfg.Engines[spec.Labels[HarnessLabel]]; ok {
		return &e
	}

	return nil
}

// entrypoint is the command the spec's workspace starts.
func (p *Provider) entrypoint(spec v1alpha1.Spec) []string {
	if e := p.engine(spec); e != nil {
		return e.Entrypoint
	}

	return p.cfg.Entrypoint
}
