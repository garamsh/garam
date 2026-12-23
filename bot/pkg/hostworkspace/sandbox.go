package hostworkspace

import (
	"errors"
	"fmt"
	"io/fs"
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
	// workFolder is the Bot's repository below DataPath (bot ADR 0059), the work folder whose
	// configuration the sandbox keeps read-only.
	workFolder = "repo"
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
	empty   string // the empty file and folder a missing configuration entry is bound from
	// The workspace's own folders, beside its data and not in it (bot ADR 0109).
	home     string // at homePath
	engine   string // at the engine's login folder below homePath
	settings string // the files of AccountLogin.Settings
}

func (p *Provider) layout(name v1alpha1.Name, egress bool) layout {
	dir := p.cfg.dir(name)
	l := layout{
		data:    filepath.Join(dir, "data"),
		tmp:     filepath.Join(dir, "scratch", "tmp"),
		run:     filepath.Join(dir, "scratch", "run"),
		control: p.cfg.controlSocket(name),
		empty:   filepath.Join(dir, "scratch", "empty"),

		home:     filepath.Join(dir, "home"),
		engine:   filepath.Join(dir, "engine"),
		settings: filepath.Join(dir, "scratch", "settings"),
	}
	if egress {
		l.egress = p.cfg.egressDir(name)
	}

	return l
}

// sendsOut reports whether a workspace of spec may send anything out: it has egress rules, or the
// place gives a rule-less workspace the public network (NET-1), or the place is in developer mode,
// where it sends anywhere, or it reaches its engine's login or the PC's egress gateway.
func (p *Provider) sendsOut(spec v1alpha1.Spec) bool {
	return p.cfg.Unsandboxed || len(spec.Egress) > 0 || p.cfg.PublicNetwork || p.reachesLogin(spec) || p.gatewayBot(spec) != ""
}

// gatewayBot is the Bot whose way through the PC's egress gateway a workspace of spec has: the one
// its spec names where the provider has a gateway, and "" otherwise. Such a workspace has its proxy
// whatever else it reaches, since the gateway serves its secrets' destinations and its model.
func (p *Provider) gatewayBot(spec v1alpha1.Spec) string {
	if p.cfg.EgressGateway == "" {
		return ""
	}

	return spec.Labels[LabelBotName]
}

// reachesLogin reports whether a workspace of spec runs on the person's login for its engine, and so
// reaches the engine's own hosts whatever its rules say.
func (p *Provider) reachesLogin(spec v1alpha1.Spec) bool {
	profile := profileOf(spec)
	dir, err := p.loginFolder(spec)

	return err == nil && dir != "" && profile.Login != "" && len(profile.Hosts) > 0
}

// sandbox is the workspace's sandbox: its folders, its socket directories, the login folder and
// the read-only paths bound in, and the helper's serve stage running the entrypoint.
func (p *Provider) sandbox(name v1alpha1.Name, spec v1alpha1.Spec, l layout) sandboxSpec {
	s := sandboxSpec{
		hostname:  string(name),
		home:      homePath,
		env:       []map[string]string{p.cfg.Env, spec.Env},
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
	for _, path := range p.cfg.ReadOnly {
		s.binds = append(s.binds, "--ro-bind", path, path)
	}
	if err := p.loginMounts(&s, spec, l); err != nil {
		s.err = err
	}
	if err := p.claudeCommand(&s, spec); err != nil {
		s.err = err
	}

	return s
}

// claudeCommandVariable names the claude command to the claude-code adapter (cmd/claude-adapter).
const claudeCommandVariable = "CLAUDE_COMMAND"

// claudeCommand gives a claude-code workspace the person's own claude command where the system's
// paths hold none: the file Config.ClaudeCommand names or links to, bound read-only at its own path
// and named to the adapter beneath what the spec sets. The link is followed at each start, so a
// workspace started after Claude Code updated itself runs the new file, and one that runs keeps the
// file it was bound. Nothing is bound where the person has no such command.
func (p *Provider) claudeCommand(s *sandboxSpec, spec v1alpha1.Spec) error {
	if p.cfg.ClaudeCommand == "" || p.engine(spec) != nil || p.onCommandPath("claude") != "" {
		return nil
	}
	file, err := filepath.EvalSymlinks(p.cfg.ClaudeCommand)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("hostworkspace: the claude command: %w", err)
	}
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return fmt.Errorf("hostworkspace: the claude command %s is not an executable file", file)
	}
	s.binds = append(s.binds, "--ro-bind", file, file)
	s.env = slices.Insert(s.env, len(s.env)-1, map[string]string{claudeCommandVariable: file})

	return nil
}

// ClaudeProgram is the file a claude-code workspace runs Claude Code from, its links followed, and
// ErrNoProgram where it has none.
func (p *Provider) ClaudeProgram() (string, fs.FileInfo, error) {
	path := p.onCommandPath("claude")
	if path == "" {
		path = p.cfg.ClaudeCommand
	}
	if path == "" {
		return "", nil, ErrNoProgram
	}
	file, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, ErrNoProgram
	}
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(file)

	return file, info, err
}

// ErrNoProgram is an engine whose own program this PC does not hold.
var ErrNoProgram = errors.New("the engine's program is not on this PC")

// onCommandPath is the executable file of that name on the host's paths a workspace looks its commands
// up on, empty where they hold none.
func (p *Provider) onCommandPath(name string) string {
	path := p.commandPath
	if path == "" {
		path = workspacePath
	}
	for _, dir := range filepath.SplitList(path) {
		file := filepath.Join(dir, name)
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return file
		}
	}

	return ""
}

// loginMounts binds the engine's login folder read-write at its path below the workspace's HOME,
// with its configuration read-only over it (bot ADR 0099), and the configuration of the work folder,
// the Bot's repository, read-only. The engine finds its login where it looks for it when the
// person runs it, so no variable points it elsewhere, and the HOME's other files, such as Claude
// Code's global configuration beside the folder, are the Bot's own. The login is the engine's: the
// provider reads no file in it.
func (p *Provider) loginMounts(s *sandboxSpec, spec v1alpha1.Spec, l layout) error {
	profile := profileOf(spec)
	repo := filepath.Join(l.data, workFolder)
	if info, err := os.Lstat(repo); err == nil && info.IsDir() {
		binds, _, err := configMounts(repo, filepath.Join(v1alpha1.DataPath, workFolder), WorkConfig, "", false)
		if err != nil {
			return err
		}
		s.binds = append(s.binds, binds...)
	}
	if p.cfg.Logins != "" {
		return p.ownMounts(s, spec, l)
	}
	dir, err := p.loginFolder(spec)
	if err != nil || dir == "" || profile.Login == "" {
		return err
	}
	target := filepath.Join(homePath, profile.Login)
	binds, placeholders, err := configMounts(dir, target, profile.Config, l.empty, !p.cfg.Unsandboxed)
	if err != nil {
		return err
	}
	s.binds = append(s.binds, "--bind", dir, target)
	s.binds = append(s.binds, binds...)
	s.placeholders = placeholders
	s.loginHosts = profile.Hosts

	return nil
}

// loginFolder is the host folder of the spec's engine login, empty where the place keeps none for
// its engine: for claude-code the account folder its LabelAccount label names (bot ADR 0077), and
// for another engine its Engine.LoginDir.
func (p *Provider) loginFolder(spec v1alpha1.Spec) (string, error) {
	if p.cfg.Logins != "" {
		return p.namedLogin(spec)
	}
	if e := p.engine(spec); e != nil {
		return e.LoginDir, nil
	}
	if !p.claudeFolders() {
		return "", nil
	}

	return p.claudeAccountFolder(spec.Labels[LabelAccount])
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

// Engine is one other harness's adapter, and the person's login folder for that engine.
type Engine struct {
	// Entrypoint is the command each workspace of the harness starts.
	Entrypoint []string
	// LoginDir is the host folder of the person's own login for the engine, the one its Profile
	// names below their home, bound read-write into each workspace of the harness (bot ADR 0099).
	// Empty, a workspace has no login of the person's.
	LoginDir string
	// Command is the engine's own program and the arguments it always takes, for a sign-in
	// (Provider.RunEngine). Empty, the program of the harness's name on the workspace's PATH.
	Command []string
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
