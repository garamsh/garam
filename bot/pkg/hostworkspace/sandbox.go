package hostworkspace

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/garamsh/garam/bot/api/engineprograms"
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
	// workFolder is the Bot's repository below DataPath (bot ADR 0059), the work folder whose
	// configuration the sandbox keeps read-only.
	workFolder = "repo"
	// agentRunDir is the folder the agent interface's token file is written to (api/agent), the
	// workspace's alone.
	agentRunDir = "/run/garam-bot"
	// workspacePath is the PATH a workspace starts with.
	workspacePath = engineprograms.SystemPath
)

// systemPaths are the host's paths a workspace sees read-only, or as the links they are.
var systemPaths = engineprograms.SystemDirs()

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
	// shares is the home of a sharer, whose data and home are that one's,
	// and ownDir the sharer's folder.
	shares v1alpha1.Name
	ownDir string
	// err is why whether the workspace shares another's data volume is not
	// known, and nothing then starts on this layout.
	err error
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
	home, err := p.cfg.homeOf(name)
	l.err = err
	if home != "" {
		of := p.cfg.dir(home)
		l.data, l.home = filepath.Join(of, "data"), filepath.Join(of, "home")
		l.shares, l.ownDir = home, dir
	}
	if egress {
		l.egress = p.cfg.egressDir(name)
	}

	return l
}

// sendsOut reports whether a workspace of spec may send anything out: it has egress rules, or the
// place gives a rule-less workspace the public network (NET-1), or it has no sandbox,
// where it sends anywhere, or it reaches its engine's login or the PC's egress gateway.
func (p *Provider) sendsOut(spec v1alpha1.Spec) bool {
	return p.unsandboxed(spec) || len(spec.Egress) > 0 || p.cfg.PublicNetwork || p.reachesLogin(spec) || p.gatewayBot(spec) != ""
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

// reachesLogin reports whether a workspace of spec runs on the person's login for its engine, or on a model
// of the engine's own, and so reaches the engine's own hosts whatever its rules say.
func (p *Provider) reachesLogin(spec v1alpha1.Spec) bool {
	profile := profileOf(spec)
	dir, err := p.namedLogin(spec)

	return err == nil && (dir != "" || p.cfg.Logins != "" && spec.Labels[LabelEngineHosts] != "") && profile.Login != "" && len(profile.Hosts) > 0
}

// sandbox is the workspace's sandbox: its folders, its socket directories, the login folder and
// the read-only paths bound in, and the helper's serve stage running the entrypoint.
func (p *Provider) sandbox(name v1alpha1.Name, spec v1alpha1.Spec, l layout, release release) sandboxSpec {
	open := p.unsandboxed(spec)
	s := sandboxSpec{
		hostname:  string(name),
		home:      homePath,
		env:       []map[string]string{p.cfg.Env, gitName(spec), worker(spec), spec.Env},
		egressDir: l.egress,
		folders: []string{
			"--bind", l.data, v1alpha1.DataPath,
			"--bind", l.tmp, "/tmp",
			"--bind", l.run, "/run",
		},
		workdir:     v1alpha1.DataPath,
		stage:       []string{"serve"},
		writable:    []string{v1alpha1.DataPath, "/tmp", "/run"},
		argv:        release.command(p.entrypoint(spec)),
		noLandlock:  p.noLandlock || open,
		keyCalls:    open,
		unsandboxed: open,
		hostNetwork: p.opened(spec),
	}
	if open {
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
	if p.opened(spec) {
		p.givePerson(&s)
	}
	p.adapterMount(&s)
	if p.grouped(spec, release) {
		// Its commands ask the runner for a group of their own.
		s.shell = true
		s.binds = append(s.binds, "--ro-bind", filepath.Join(p.cfg.runnerDir(name), moveDirName), guest.MoveDir)
		s.stage = append(s.stage, "--socket-dir", guest.MoveDir)
		s.env = slices.Insert(s.env, 1, map[string]string{
			shellPrefixVariable: guest.ShellPath, "PATH": guest.BigDir + ":" + workspacePath,
		})
	}
	if err := p.loginMounts(&s, spec, l); err != nil {
		s.err = err
	}
	if err := p.claudeCommand(&s, spec); err != nil {
		s.err = err
	}
	if _, err := p.fetchedMount(&s, harnessOf(spec)); err != nil {
		s.err = err
	}
	p.opencodeCommand(&s, spec)

	return s
}

// shellPrefixVariable names to the claude-code adapter the program it has
// the engine put before every command. The adapter spells it for itself.
const shellPrefixVariable = "GARAM_BOT_SHELL_PREFIX"

// limited reports whether a run of release is one Config.Limits holds: a
// unit's, of this program's own version.
func (p *Provider) limited(release release) bool {
	return p.cfg.Limits != nil && p.cfg.StartRunner != nil && release.dir == ""
}

// grouped reports whether a run of spec has a group for each command: a
// limited one of claude-code, the one engine measured to take a prefix
// for every command (garam ADR-0469 decision 4).
func (p *Provider) grouped(spec v1alpha1.Spec, release release) bool {
	return p.limited(release) && p.engine(spec) == nil
}

// adapterPath is where a workspace has its adapter that no other mount shows.
const adapterPath = "/.garam/adapter"

// adapterMount shows the sandbox the adapter its command runs, read-only, where neither the system's paths
// nor the place's read-only ones do: the file alone, at a path of its own, so that nothing of the folder it
// is in, such as a version of garam in the person's home, is there.
func (p *Provider) adapterMount(s *sandboxSpec) {
	file := s.argv[0]
	shown := func(dir string) bool { return within(file, dir) }
	if s.unsandboxed || !filepath.IsAbs(file) || slices.ContainsFunc(systemPaths, shown) || slices.ContainsFunc(p.cfg.ReadOnly, shown) {
		return
	}
	s.binds = append(s.binds, "--ro-bind", file, adapterPath)
	s.argv = append([]string{adapterPath}, s.argv[1:]...)
}

// claudeCommandVariable names the claude command to the claude-code adapter (cmd/claude-adapter).
const claudeCommandVariable = "CLAUDE_COMMAND"

// GitNameVariable is the variable in which a workspace on a person's
// PC names its Bot to the adapter, which writes the Bot's git identity
// of it. The adapters spell it for themselves.
const GitNameVariable = "GARAM_BOT_GIT_NAME"

// WorkerVariable is the variable in which a workspace tells its adapter that
// its Bot works for another as a worker, which has no memory.
const WorkerVariable = "GARAM_BOT_WORKER"

// claudeCommand gives a claude-code workspace the claude it would otherwise not find: the file the
// system's paths link to where the sandbox does not show it (outOfView), and, where they hold none, the
// person's own, the file Config.ClaudeCommand names or links to. It is bound read-only at its own path
// and named to the adapter beneath what the spec sets. The link is followed at each start, so a
// workspace started after Claude Code updated itself runs the new file, and one that runs keeps the
// file it was bound. Nothing is bound where the person has no such command.
func (p *Provider) claudeCommand(s *sandboxSpec, spec v1alpha1.Spec) error {
	if p.engine(spec) != nil || p.cfg.Fetched != nil {
		return nil
	}
	file := p.outOfView("claude", s.unsandboxed)
	if file == "" {
		if p.cfg.ClaudeCommand == "" || p.onCommandPath("claude") != "" {
			return nil
		}
		var err error
		file, err = filepath.EvalSymlinks(p.cfg.ClaudeCommand)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("hostworkspace: the claude command: %w", err)
		}
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
			return fmt.Errorf("hostworkspace: the claude command %s is not an executable file", file)
		}
	}
	s.binds = append(s.binds, "--ro-bind", file, file)
	// Before the spec's own, which a login's may follow.
	s.env = slices.Insert(s.env, 1, map[string]string{claudeCommandVariable: file})

	return nil
}

// opencodeDir is the folder of a sandbox that holds the person's own
// opencode and nothing else.
const opencodeDir = "/.garam/engine"

// opencodeCommand gives an opencode workspace the person's own opencode (giveOpencode).
func (p *Provider) opencodeCommand(s *sandboxSpec, spec v1alpha1.Spec) {
	if spec.Labels[HarnessLabel] == "opencode" {
		p.giveOpencode(s)
	}
}

// giveOpencode gives a sandbox that runs opencode the person's own, the file Config.OpencodeCommand names
// where engineprograms.OwnOpencode takes it, where the system's paths hold none the sandbox sees: that file
// alone, read-only, first on the sandbox's PATH (bot ADR 0157). A sandbox built after opencode updated itself
// runs the new file, and one that runs keeps the file it was bound. It gives none where the place fetches
// engines (Config.Fetched), whose opencode is the only one a sandbox has.
func (p *Provider) giveOpencode(s *sandboxSpec) {
	if p.cfg.Fetched != nil {
		return
	}
	if p.onCommandPath("opencode") != "" && p.outOfView("opencode", s.unsandboxed) == "" {
		return
	}
	file, ok := engineprograms.OwnOpencode(p.cfg.OpencodeCommand)
	if !ok {
		return
	}
	dir := opencodeDir
	if s.unsandboxed {
		dir = filepath.Dir(file)
	} else {
		s.binds = append(s.binds, "--ro-bind", file, filepath.Join(opencodeDir, "opencode"))
	}
	// Beneath what the spec sets.
	s.env = slices.Insert(s.env, min(1, len(s.env)), map[string]string{"PATH": dir + ":" + workspacePath})
}

// outOfView is the real file of the command name on the search path where a link leads it out of what a
// workspace sees, as one into the person's home does, and empty where the workspace sees it or there is
// none. A workspace runs it by that file, which it is bound. Only a program of one file runs this way.
func (p *Provider) outOfView(name string, open bool) string {
	found := p.onCommandPath(name)
	if found == "" || open {
		return ""
	}
	file, err := filepath.EvalSymlinks(found)
	if err != nil || file == found {
		return ""
	}
	shown := func(dir string) bool { return within(file, dir) }
	if slices.ContainsFunc(systemPaths, shown) || slices.ContainsFunc(p.cfg.ReadOnly, shown) ||
		slices.ContainsFunc(filepath.SplitList(p.searchPath()), shown) {
		return ""
	}

	return file
}

// MissingPrograms answers those of harness's programs that a workspace
// finds no command of, none where the place names the engine's own
// program (Engine.Command). The one the adapter starts is missing too
// where it links to a file the workspace does not see (outOfView). What
// runs Claude Code and a sign-in of Codex is given such a file. Where the
// place fetches engines (Config.Fetched), a program is missing where it has
// not been fetched, whatever the system holds.
func (p *Provider) MissingPrograms(harness string) []string {
	if p.cfg.Fetched != nil {
		return slices.DeleteFunc(engineprograms.Of(harness), func(program string) bool {
			file, _ := p.cfg.Fetched(program)
			return file != ""
		})
	}
	if e, ok := p.cfg.Engines[harness]; ok && len(e.Command) > 0 {
		return nil
	}

	missing := engineprograms.Missing(harness, p.searchPath(), "")
	programs := engineprograms.Of(harness)
	if harness == ClaudeHarness || len(programs) == 0 {
		return missing
	}
	if harness == "opencode" {
		if _, ok := engineprograms.OwnOpencode(p.cfg.OpencodeCommand); ok {
			return nil
		}
	}
	if starts := programs[len(programs)-1]; p.outOfView(starts, false) != "" {
		missing = append(missing, starts)
	}

	return missing
}

// searchPath is the host's paths a workspace looks its commands up on.
func (p *Provider) searchPath() string { return cmp.Or(p.commandPath, workspacePath) }

// ClaudeProgram is the file a claude-code workspace runs Claude Code from, its links followed, and
// ErrNoProgram where it has none.
func (p *Provider) ClaudeProgram() (string, fs.FileInfo, error) {
	var path string
	if p.cfg.Fetched != nil {
		path, _ = p.cfg.Fetched("claude")
	} else {
		path = engineprograms.Claude(p.searchPath(), p.cfg.ClaudeCommand)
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
	for _, dir := range filepath.SplitList(p.searchPath()) {
		file := filepath.Join(dir, name)
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return file
		}
	}

	return ""
}

// workBinds lay over the home at data the configuration of its work
// folder, read-only.
func workBinds(data string) ([]string, error) {
	repo := filepath.Join(data, workFolder)
	if info, err := os.Lstat(repo); err != nil || !info.IsDir() {
		return nil, nil
	}
	var binds []string
	// A mount point is not renamed, so no other folder takes the place of one that holds the configuration.
	for _, dir := range []string{"", ".git"} {
		if info, err := os.Lstat(filepath.Join(repo, dir)); err == nil && info.IsDir() {
			binds = append(binds, "--bind", filepath.Join(repo, dir), filepath.Join(v1alpha1.DataPath, workFolder, dir))
		}
	}
	kept, _, err := configMounts(repo, filepath.Join(v1alpha1.DataPath, workFolder), WorkConfig, "", false)

	return append(binds, kept...), err
}

// loginMounts binds the configuration of the work folder, the Bot's repository, read-only, and where the
// place has login folders the workspace's own engine folder with the login its label names (ownMounts).
func (p *Provider) loginMounts(s *sandboxSpec, spec v1alpha1.Spec, l layout) error {
	binds, err := workBinds(l.data)
	if err != nil {
		return err
	}
	s.binds = append(s.binds, binds...)
	if p.cfg.Logins == "" {
		return nil
	}

	for _, m := range sharedMounts {
		s.binds = append(s.binds, "--bind", l.sharedFolder(m.inData, m.own), filepath.Join(v1alpha1.DataPath, m.inData))
	}

	return p.ownMounts(s, spec, l)
}

// unsandboxedMounts lays out the files of a run with no sandbox: the host's as they are, devices and all, with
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
	// names below their home, where the records of earlier runs are. No workspace is shown it. One of an
	// engine that runs on a key alone (Profile.KeyOnly) is refused, since nothing is done in it.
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

// gitName names the spec's Bot to its adapter, for the git identity of
// what it commits.
func gitName(spec v1alpha1.Spec) map[string]string {
	if name := spec.Labels[LabelBotName]; name != "" {
		return map[string]string{GitNameVariable: name}
	}

	return nil
}

// worker tells the adapter that the spec's Bot works for another as a worker.
func worker(spec v1alpha1.Spec) map[string]string {
	if spec.Labels[LabelWorker] != "" {
		return map[string]string{WorkerVariable: "true"}
	}

	return nil
}
