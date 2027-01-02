package hostworkspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/internal/isolation"
)

// maxSocketPath is the longest Unix socket path the kernel takes, less its terminating zero.
const maxSocketPath = 107

// Config is what the place decides about its host sandbox.
type Config struct {
	// Place names this provider's workspaces apart from another place's under the same folders: a
	// DNS label.
	Place string
	// StateDir is the folder each workspace's record, data and log live under, one folder for each.
	StateDir string
	// RuntimeDir is the folder of the sockets the provider serves each workspace on, which lasts no
	// longer than the host's session, such as $XDG_RUNTIME_DIR/garam-bot. Its path is short, since a
	// socket's path is at most 107 bytes.
	RuntimeDir string
	// Bwrap is the bubblewrap program. Empty, "bwrap" is looked up on PATH.
	Bwrap string
	// Helper is the program that runs the guest helper's stages (package guest), and HelperArgs come
	// before the stage's name, such as garam-bot and "sandbox-guest". Empty, the running program.
	Helper     string
	HelperArgs []string
	// RunnerArgs come before a runner's own arguments to the same program, such as "workspace-runner":
	// what then runs is RunnerMain, one process for each run of a workspace.
	RunnerArgs []string
	// StartRunner, where set, has another than this process start the runner id, which runs on the folder id
	// of RunnersDir, in place of one that ended: a unit of the person's service manager. Such a runner
	// outlives the provider, and one made anew takes it over (garam ADR-0395). Nil, each runner is a child
	// of this process and ends with it.
	StartRunner func(ctx context.Context, id string) error
	// StaysOn, where set, is asked as the provider closes whether one made anew takes over what StartRunner
	// started. Where none does, each ends before Close returns.
	StaysOn func() bool
	// RunnersDir is the folder of the runners' folders, as short and as private as RuntimeDir, which it is
	// where empty. One that StartRunner starts needs one that lasts as long as it does.
	RunnersDir string
	// RunnerVersion is the version of the program that StartRunner is to run, which it reads in the runner's
	// folder. A workspace that runs on another is made again at its next Create (Replaces).
	RunnerVersion string
	// Before, where set, is asked at each run made for the version before the program's own, and the folder of
	// its files: while the program is on trial, what it starts is of the version it may go back to (garam
	// ADR-0395). An empty version is the program's own. It holds only where StartRunner is set.
	Before func() (version, dir string)
	// Entrypoint is the command each workspace starts, the harness's adapter, run in the workspace
	// with the workspace's environment. The workspace ends when it ends.
	Entrypoint []string
	// ReadOnly are host paths a workspace sees read-only at the same path beside the system's, such as
	// the folder the harness is installed in. New refuses one that is, holds or lies in a folder of the
	// place's own, and leaves out and logs one of which that is true of an engine folder of the person's:
	// it names no workspace, so which of them needs the path cannot be told.
	ReadOnly []string
	// Env is the environment every workspace starts with, beneath what its spec sets.
	Env map[string]string
	// ClaudeCommand is the person's own claude command on the host, a file or a link to one, such as
	// the link Claude Code's installer makes below their home. Where the system's paths hold no
	// claude, a claude-code workspace sees the file it names read-only and runs it (bot ADR 0099
	// decision 1). Empty, a workspace runs the system's alone.
	ClaudeCommand string
	// Fetched, where set, answers the file of an engine's program that the place fetched, empty for one
	// it has not. An engine's programs are then taken from there alone, whatever the system holds: a
	// workspace is given the file read-only and does not start without it, and ClaudeCommand is not
	// read (garam ADR-0502).
	// For one that is a script it answers the file that runs it too.
	Fetched func(program string) (file, runner string)
	// OpencodeCommand is where the person's own opencode is on the host, such as
	// ~/.opencode/bin/opencode, which an opencode workspace is given where the system's paths hold none it
	// sees (bot ADR 0157). Empty gives none.
	OpencodeCommand string
	// PublicNetwork lets a workspace whose spec has no egress rule reach public addresses through the
	// proxy, and nothing private, link-local or of the host (NET-1). Off, such a workspace sends
	// nothing out.
	PublicNetwork bool
	// EgressGateway is the folder of the PC's egress gateway, sluice run on its own by the desktop
	// app (package egresssocket, bot ADR 0096 decision 5). Set, a workspace whose spec names its Bot
	// sends each destination the gateway serves for that Bot through the Bot's proxy socket, and an
	// absolute http URL of the host egresssocket.LLMHost to the Bot's LLM socket; every other
	// destination is held to the rules above as without it. Its tools trust the CA the gateway makes
	// for the Bot (egresssocket.CAFile) beside the host's roots. Empty, no workspace reaches a gateway.
	EgressGateway string
	// LoginDir is the person's own Claude Code configuration folder, and ClaudeAccounts the folder of the
	// whole Claude Code folders an earlier daemon kept for each further account. Neither is shown to a
	// workspace: New refuses a Logins that holds or lies in one of them, and a workspace is refused a
	// path of ClaudeAccounts.
	LoginDir, ClaudeAccounts string
	// PersonHome is the home of the person whose own choice about an engine's statistics and error reports
	// each start follows (bot ADR 0109 decision 23). Empty, none is read.
	PersonHome string
	// PersonSession answers the variables by which a program reaches the services of the person's own session,
	// such as its bus and its ssh agent (SessionNames). It is asked at each start of a run of a Bot whose
	// isolation is off, which is given them, with PersonHome as the HOME of its harness. No other run is.
	PersonSession func() map[string]string
	// Hidden are further folders of the person's, there or not yet, that no workspace is shown: their
	// engines', and those garam's versions, their launcher's state and the egress gateway are in.
	Hidden []string
	// Logins, where set, is the folder of the engine accounts' login folders, one for each account at
	// <harness>/<account>, and turns the place to them (bot ADR 0109): a workspace sees its engine
	// folder and HOME, its own alone, and the login folder of the account its LabelAccount label
	// names. A workspace whose label names none has no login. New refuses it with ErrFollowsLinks on a host that cannot keep the logins safe from
	// a workspace's links. Empty, no workspace has a login.
	Logins string
	// LoginStops, where set, is told of each Bot whose running workspace is about to be stopped because
	// its account was signed in to anew, lost its login or gave way to another.
	LoginStops func(bot string)
	// Engines are the other harnesses' adapters, by the harness a spec's HarnessLabel names, each
	// with the person's own folder for that engine where there is one. A spec with no label is
	// claude-code's, which Entrypoint serves.
	Engines map[string]Engine
	// Unisolates, where set, reports whether the owner turned off, at this PC, the isolation of the Bot
	// of an identity (LabelUnisolated). Nil, no Bot's is.
	Unisolates func(uid string) bool
	// AccountOwner, where set, answers the identity of the Bot whose own login an account of Logins is,
	// empty for an account of the place. Only that Bot's unisolated run is given such a login.
	AccountOwner func(harness, account string) string
	// Limits, where set, are the ceilings of this PC's Bots (garam
	// ADR-0469). They hold a workspace whose runner StartRunner started,
	// of the program's own version. A claude-code workspace has its
	// conversation and each command limited apart, and one of another
	// engine is one group with its Bot's whole limit, which is the unit's.
	Limits func() Limits
	// Room, where set with Limits, is the socket a Room serves, which a
	// runner asks before it starts a command of the engine's shell tool.
	Room string
	// Chosen, where set, are the resources of spec that somebody chose, a
	// zero being one nobody did: Limits lowers a Bot to these, and to
	// spec's own where it is nil.
	Chosen func(spec v1alpha1.Spec) v1alpha1.Resources
	// LimitUnit holds the unit of the runner id to bound, once
	// StartRunner started it and before it has a sandbox. Where it fails,
	// the unit runs all the same, unless LimitsRequired.
	// It is asked only where Limits is set.
	LimitUnit func(ctx context.Context, id string, bound Bound) error
	// LimitsRequired starts no workspace whose unit LimitUnit does not hold
	// (garam ADR-0477 decision 2).
	LimitsRequired bool
	// Progress, where set, is told as New has taken over, started or recorded as stopped one more workspace,
	// from several goroutines at once.
	Progress func()
	// Logger is where the provider logs. Nil, slog.Default.
	Logger *slog.Logger
}

// Provider implements v1alpha1.Provider on the host, in a sandbox for each workspace.
type Provider struct {
	cfg        Config
	bubblewrap bubblewrap
	log        *slog.Logger
	// noLandlock leaves Landlock off in a sandbox, so a test can show what it alone refuses.
	noLandlock bool
	// commandPath is where a workspace's commands are looked for on the host, workspacePath where
	// it is empty: a test names folders of its own.
	commandPath string
	// folderPrograms is a folder whose programs a folder command finds before
	// the system's, empty outside tests.
	folderPrograms string
	// settings is what the place decided of a sandbox, told apart (Config.settings).
	settings string
	// network is how the egress proxies reach the outside, the system's where zero.
	network hostnet.Net
	// spawn starts the runner of a workspace on the folder made for it, the program's by default.
	spawn func(args []string, dir string) (runnerProcess, error)

	// forgetting holds, by workspace name, the lock of what is still to remove of
	// opencode's.
	forgetting sync.Map

	// mu guards live and every record's file: a call reads and writes a workspace's record and its
	// processes while it holds mu, and waits for a process with mu released.
	mu   sync.Mutex
	live map[v1alpha1.Name]*process
	// unheld is the runs with no sandbox whose runners could not be taken over, guarded by mu.
	unheld []unheldRun
	// admitLogin is AdmitLogins's, guarded by mu.
	admitLogin func(harness, account, bot string) error
	// admitConfined is AdmitConfined's, guarded by mu.
	admitConfined func(file string) error
	// closed is set once Close ended the workspaces: a start that was making folders ready then ends.
	closed bool
	// starts is held by the one call that makes, starts or deletes a workspace, by its name, and
	// accounts is read-held while a workspace of a login starts and held while a sign-in takes the
	// login's place, by harness and account. A lock of starts is taken before one of accounts, that
	// before one of homes, and all before mu.
	starts, accounts locks
	// homes holds off the removal of a workspace's data while a workspace
	// that shares it starts. A lock of starts is taken before one of homes,
	// and so is one of accounts: a start reads its account and then its
	// home, and one that takes its home's lock to ready the repository holds
	// its account already, which a waiting sign-in would otherwise close
	// into a cycle.
	homes locks
	// copies holds off the removal of a workspace while a copy reaches its
	// folder. A lock of starts is taken before one of copies, and that
	// before mu; a copy takes none of starts, and the worker's of copies
	// before the lead's.
	copies copies
	// gitHub is where a fetch and a push reach, GitHub where unset.
	gitHub gitHubRemote
	// renewalWait is the constant of its name, but for a test's.
	renewalWait time.Duration
	renewals    renewals
	// maxBundle and minFree are the constants of their names, but for a
	// test's.
	maxBundle, minFree int64
}

// locks are locks by a key, each made when it is first asked for.
type locks struct{ held sync.Map }

func (l *locks) of(key string) *sync.RWMutex {
	lock, _ := l.held.LoadOrStore(key, new(sync.RWMutex))

	return lock.(*sync.RWMutex) //nolint:forcetypeassert // the map holds nothing else
}

var _ v1alpha1.Provider = (*Provider)(nil)

// New returns a Provider and starts again each workspace recorded as running. It refuses a host or
// a config it cannot run: what Check refuses, a missing helper or entrypoint, or a socket folder
// whose path is too long.
func New(cfg Config) (*Provider, error) {
	if _, err := v1alpha1.ParseName(cfg.Place); err != nil {
		return nil, errors.New("hostworkspace: the place is a DNS label")
	}
	if cfg.RunnersDir == "" {
		cfg.RunnersDir = cfg.RuntimeDir
	}
	if !filepath.IsAbs(cfg.RunnersDir) || filepath.Clean(cfg.RunnersDir) != cfg.RunnersDir {
		return nil, fmt.Errorf("hostworkspace: the runners' folder %q is not a clean absolute path", cfg.RunnersDir)
	}
	box, err := preflight(cfg.RuntimeDir, filepath.Join(cfg.egressDir("x"), egressSocketName), cfg.Bwrap, cfg.Helper, cfg.HelperArgs)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(cfg.StateDir) {
		return nil, fmt.Errorf("hostworkspace: the state folder %q is not an absolute path", cfg.StateDir)
	}
	if len(cfg.Entrypoint) == 0 {
		return nil, errors.New("hostworkspace: no entrypoint")
	}
	if len(cfg.RunnerArgs) == 0 {
		return nil, errors.New("hostworkspace: no arguments of the workspaces' runner")
	}
	if cfg.LoginDir != "" && (!filepath.IsAbs(cfg.LoginDir) || filepath.Clean(cfg.LoginDir) != cfg.LoginDir || cfg.LoginDir == "/") {
		return nil, fmt.Errorf("hostworkspace: login folder %q is not a clean absolute path below the root", cfg.LoginDir)
	}
	if cfg.ClaudeAccounts != "" && (!filepath.IsAbs(cfg.ClaudeAccounts) || filepath.Clean(cfg.ClaudeAccounts) != cfg.ClaudeAccounts || cfg.ClaudeAccounts == "/" || cfg.LoginDir != "" && (cfg.ClaudeAccounts == cfg.LoginDir || strings.HasPrefix(cfg.ClaudeAccounts, cfg.LoginDir+"/"))) {
		return nil, fmt.Errorf("hostworkspace: the Claude accounts folder %q is not a clean absolute path outside the login folder", cfg.ClaudeAccounts)
	}
	if cfg.Logins != "" && (!filepath.IsAbs(cfg.Logins) || filepath.Clean(cfg.Logins) != cfg.Logins || cfg.Logins == "/") {
		return nil, fmt.Errorf("hostworkspace: the logins folder %q is not a clean absolute path below the root", cfg.Logins)
	}
	if err := cfg.checkLogins(); err != nil {
		return nil, err
	}
	if err := cfg.checkEgressGateway(); err != nil {
		return nil, err
	}
	for harness, e := range cfg.Engines {
		if harness == ClaudeHarness || len(e.Entrypoint) == 0 {
			return nil, fmt.Errorf("hostworkspace: engine %q is claude-code's or has no entrypoint", harness)
		}
		if e.LoginDir != "" && Profiles[harness].KeyOnly() {
			return nil, fmt.Errorf("hostworkspace: engine %q runs on a model key alone, and the place has nothing to do in %q", harness, e.LoginDir)
		}
		if e.LoginDir != "" && (!filepath.IsAbs(e.LoginDir) || filepath.Clean(e.LoginDir) != e.LoginDir || e.LoginDir == "/") {
			return nil, fmt.Errorf("hostworkspace: engine %q: login folder %q is not a clean absolute path below the root", harness, e.LoginDir)
		}
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Progress == nil {
		cfg.Progress = func() {}
	}
	shown := make([]string, 0, len(cfg.ReadOnly))
	for _, p := range cfg.ReadOnly {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p || p == "/" {
			return nil, fmt.Errorf("hostworkspace: read-only path %q is not a clean absolute path below the root", p)
		}
		if other, ok := overlapping(p, cfg.placeFolders()); ok {
			return nil, fmt.Errorf("hostworkspace: read-only path %q holds or lies in %q, which holds what no workspace is shown by path: other bots' folders", p, other)
		}
		if other, ok := overlapping(p, cfg.personsFolders()); ok {
			cfg.Logger.Error("no workspace is shown this read-only path: it holds or lies in a folder kept from every workspace, such as the person's own engine folder with their login and conversations", "path", p, "folder", other)
			continue
		}
		shown = append(shown, p)
	}
	cfg.ReadOnly = shown
	if cfg.OpencodeCommand != "" && (!filepath.IsAbs(cfg.OpencodeCommand) || filepath.Clean(cfg.OpencodeCommand) != cfg.OpencodeCommand) {
		return nil, fmt.Errorf("hostworkspace: the opencode command %q is not a clean absolute path", cfg.OpencodeCommand)
	}
	if cfg.ClaudeCommand != "" && (!filepath.IsAbs(cfg.ClaudeCommand) || filepath.Clean(cfg.ClaudeCommand) != cfg.ClaudeCommand) {
		return nil, fmt.Errorf("hostworkspace: the claude command %q is not a clean absolute path", cfg.ClaudeCommand)
	}
	for _, dir := range []string{cfg.placeDir(), cfg.RuntimeDir, cfg.RunnersDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("hostworkspace: %w", err)
		}
	}
	p := &Provider{cfg: cfg, bubblewrap: box, spawn: box.spawnRunner, log: cfg.Logger, live: map[v1alpha1.Name]*process{}, renewalWait: renewalWait, settings: cfg.settings()}
	if cfg.Logins != "" {
		if err := p.checkFollowsNoLink(); err != nil {
			return nil, err
		}
	}
	p.sweepCopies()
	if err := p.resume(); err != nil {
		return nil, err
	}

	return p, nil
}

// Close keeps the workspaces' records and lets their runners go: one that StartRunner started runs on until
// a provider made again takes it over, or for runnerLease, unless StaysOn says that none will. Any other ends
// with its workspace, which a provider made again starts where it is recorded as running.
func (p *Provider) Close() error {
	p.mu.Lock()
	p.closed = true
	procs := make([]*process, 0, len(p.live))
	for _, proc := range p.live {
		procs = append(procs, proc)
	}
	p.mu.Unlock()
	stays := p.staysOn()
	for _, proc := range procs {
		if stays && proc.runner != nil {
			proc.runner.leave()
			continue
		}
		proc.kill()
	}

	return nil
}

// staysOn reports whether the workspaces outlive this provider.
func (p *Provider) staysOn() bool {
	return p.cfg.StartRunner != nil && (p.cfg.StaysOn == nil || p.cfg.StaysOn())
}

// Capabilities reports the host tools (HOST-1), stdin, labels and socket directories, each bound
// read-only (SOCK-1). Egress rules are enforced by the proxy. No snapshot is taken (SNAP-3).
func (p *Provider) Capabilities(context.Context) (v1alpha1.Capabilities, error) {
	return v1alpha1.Capabilities{
		// A sharer's records stay its own only in an engine folder of its own.
		SharedHome:    p.cfg.Logins != "",
		HostTools:     true,
		Stdin:         true,
		Labels:        true,
		Sockets:       true,
		BoundedRead:   true,
		Egress:        true,
		PublicNetwork: p.cfg.PublicNetwork,
	}, nil
}

// otherPrincipalsPath answers the folder of the host that holds what belongs to more than one bot, or
// to a bot other than the one that asks: the state folder with every workspace's data, the runtime
// folder with their sockets, the engine accounts' folders, the person's own engine folders with their
// login and conversations, and the egress gateway's folder with every
// Bot's proxy and LLM sockets, its control socket and the desktop's token broker. It answers it
// where path is that folder, holds it or lies in it, since a bind of such a path shows a workspace
// what another bot keeps. Both are compared as written and as the host resolves them, since a bind
// follows a link at its source.
func (c Config) otherPrincipalsPath(path string) (string, bool) {
	return overlapping(path, append(c.placeFolders(), c.personsFolders()...))
}

// placeFolders are the folders of the place's own that no workspace is shown by path.
func (c Config) placeFolders() []string {
	return []string{c.StateDir, c.RuntimeDir, c.RunnersDir, c.Logins, c.EgressGateway, isolation.Dir}
}

// personsFolders are the person's own engine folders and those of the engine accounts an earlier daemon
// kept, there or not yet.
func (c Config) personsFolders() []string {
	dirs := append([]string{c.LoginDir, c.ClaudeAccounts}, c.Hidden...)
	for _, e := range c.Engines {
		dirs = append(dirs, e.LoginDir)
	}

	return dirs
}

// overlapping answers the one of dirs that path is, holds or lies in, as written or as the host resolves
// them.
func overlapping(path string, dirs []string) (string, bool) {
	paths := []string{path, resolve(path)}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, d := range []string{dir, resolve(dir)} {
			for _, p := range paths {
				if within(p, d) || within(d, p) {
					return dir, true
				}
			}
		}
	}

	return "", false
}

// checkLogins refuses a logins folder that holds or lies in another folder of the place or of the
// person's: a start removes everything but the login from an account's login folder.
func (c Config) checkLogins() error {
	if c.Logins == "" {
		return nil
	}
	others := []string{c.StateDir, c.RuntimeDir, c.RunnersDir, c.LoginDir, c.ClaudeAccounts, c.EgressGateway}
	for _, e := range c.Engines {
		others = append(others, e.LoginDir)
	}
	for _, dir := range others {
		if dir == "" {
			continue
		}
		for _, d := range []string{dir, resolve(dir)} {
			for _, l := range []string{c.Logins, resolve(c.Logins)} {
				if within(l, d) || within(d, l) {
					return fmt.Errorf("hostworkspace: the logins folder %q holds or lies in %q, and everything but the logins is removed from it", c.Logins, dir)
				}
			}
		}
	}

	return nil
}

// checkEgressGateway refuses an egress gateway's folder that is not a clean absolute path below the
// root, or that a workspace would see through a folder every sandbox binds: a system path, the login
// folder, an engine's login folder or the Claude accounts' folder. Seen there, a workspace would
// connect to every Bot's proxy and LLM sockets by their paths, the gateway's control socket and the
// desktop's token broker among them, where it is to reach its own Bot's alone and through its proxy
// (bot ADR 0096 decision 5, garam ADR-0346 decision 1).
func (c Config) checkEgressGateway() error {
	gateway := c.EgressGateway
	if gateway == "" {
		return nil
	}
	if !filepath.IsAbs(gateway) || filepath.Clean(gateway) != gateway || gateway == "/" {
		return fmt.Errorf("hostworkspace: the egress gateway's folder %q is not a clean absolute path below the root", gateway)
	}
	bound := slices.Clone(systemPaths)
	bound = append(bound, c.LoginDir, c.ClaudeAccounts, c.Logins)
	for _, e := range c.Engines {
		bound = append(bound, e.LoginDir)
	}
	for _, dir := range bound {
		if dir == "" {
			continue
		}
		for _, d := range []string{dir, resolve(dir)} {
			for _, g := range []string{gateway, resolve(gateway)} {
				if within(g, d) {
					return fmt.Errorf("hostworkspace: the egress gateway's folder %q lies in %q, which every workspace sees, and no workspace reaches another Bot's sockets by path", gateway, dir)
				}
			}
		}
	}

	return nil
}

// resolve is path with every link of it that exists followed: its deepest existing folder is resolved
// and the rest, which is not there to be a link, is kept. An unreadable path is answered as it is.
func resolve(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest)
		}
		if p == filepath.Dir(p) {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// within reports whether path is dir or lies in it.
func within(path, dir string) bool {
	path, dir = filepath.Clean(path), filepath.Clean(dir)

	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

// placeDir is the folder of the place's workspaces.
func (c Config) placeDir() string { return filepath.Join(c.StateDir, c.Place) }

// dir is the folder of one workspace: its record, data, scratch and log.
func (c Config) dir(name v1alpha1.Name) string { return filepath.Join(c.placeDir(), string(name)) }

// runnerID names the runner of a workspace, and its folder, by a digest of the place and the name, which
// keeps a socket's path short.
func (c Config) runnerID(name v1alpha1.Name) string {
	sum := sha256.Sum256([]byte(c.Place + "/" + string(name)))

	return hex.EncodeToString(sum[:8])
}

// runnerDir is the folder of the workspace's runner.
func (c Config) runnerDir(name v1alpha1.Name) string {
	return filepath.Join(c.RunnersDir, c.runnerID(name))
}

func (c Config) controlSocket(name v1alpha1.Name) string {
	return filepath.Join(c.runnerDir(name), runnerGuestName)
}

func (c Config) egressDir(name v1alpha1.Name) string {
	return filepath.Join(c.runnerDir(name), runnerEgressName)
}

// settings tells apart what the place decided of a workspace's sandbox beside its spec and the version that
// runs it: a run on others is of a place that decided otherwise.
func (c Config) settings() string {
	logins := map[string]string{}
	for harness, e := range c.Engines {
		logins[harness] = e.LoginDir
	}

	return digest(struct {
		ReadOnly        []string
		Env             map[string]string
		ClaudeCommand   string
		OpencodeCommand string
		PublicNetwork   bool
		EgressGateway   string
		LoginDir        string
		Logins          string
		Engines         map[string]string
		PersonHome      string
		Fetched         bool
	}{c.ReadOnly, c.Env, c.ClaudeCommand, c.OpencodeCommand, c.PublicNetwork, c.EgressGateway, c.LoginDir, c.Logins, logins, c.PersonHome, c.Fetched != nil})
}
