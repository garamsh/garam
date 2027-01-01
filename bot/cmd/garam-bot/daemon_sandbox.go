package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/api/engineprograms"
	workspacev1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/internal/engines"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// hostProvider is the name of the host sandbox provider, as a WorkspaceClass names it (ADR 0220).
const hostProvider = "host-sandbox"

// The host sandbox's defaults, where the package installs the adapter. Its runtime folder is under
// the daemon's runtime folder (daemonPaths).
const (
	defaultSandboxEntrypoint    = "/usr/lib/garam-bot/claude-adapter"
	defaultSandboxACPEntrypoint = "/usr/lib/garam-bot/acp-adapter"
)

// installedBeside is the adapter in the program's own folder, as in each version of the garam package (garam
// ADR-0395), and the path given, the garam-bot-daemon package's, where none is there.
func installedBeside(path string) string {
	program, err := os.Executable()
	if err != nil {
		return path
	}
	beside := filepath.Join(filepath.Dir(program), filepath.Base(path))
	if info, err := os.Stat(beside); err != nil || !info.Mode().IsRegular() {
		return path
	}

	return beside
}

// sandboxConfig is what the daemon's flags set of the host sandbox.
type sandboxConfig struct {
	// off turns the host sandbox off; at a PC it is linked unless this is set (ADR 0220 decision 3).
	off bool
	// entrypoint is the harness's adapter each workspace starts.
	entrypoint string
	// acpEntrypoint is the ACP adapter the other harnesses' workspaces start, given the harness's
	// name.
	acpEntrypoint string
	// bwrap is the bubblewrap program, looked up on PATH where it is empty.
	bwrap string
	// readOnly are host paths each workspace sees read-only at the same path, such as the folder
	// the harness is installed in.
	readOnly []string
	// runtimeDir is the folder of the sockets the provider serves each workspace on.
	runtimeDir string
	// room is the socket of the wait for room, empty for none.
	room string
	// runnerUnit is the template unit each workspace's runner is an instance of, and runnersDir the folder of
	// their folders; both empty, a runner is the daemon's child.
	runnerUnit, runnersDir string
	// daemonUnitFile is the file of the daemon's own unit, which tells whether the next daemon takes over what
	// runs (staysOn); empty where it is not known.
	daemonUnitFile string
	// claudeCommand is the person's own claude command, which a claude-code workspace runs where the
	// system's paths hold none (ADR 0099 decision 1); empty, a workspace runs the system's alone.
	claudeCommand   string
	opencodeCommand string
	// enginesDir is the folder the engines are fetched to and looked for in, empty where the PC's own
	// are used (garam ADR-0502), and engines what fetches into it.
	enginesDir string
	engines    *engines.Manager
	// engineList is what may be fetched, this release's list where nil. No flag sets it.
	engineList *engines.List
	// engineClient fetches them, a client of its own where nil. No flag sets it.
	engineClient *http.Client
	// limits holds the Bots to this PC's numbers, and unlimited says why it is nil where the host
	// sandbox is on (limitBots).
	limits          *pcLimits
	unlimited       string
	unlimitedReason string
	// limitsRequired starts no Bot that limits do not hold: the daemon is
	// in a Linux of garam's own on a PC (garam ADR-0477 decision 2).
	limitsRequired bool
	// chosen are the resources of a workspace's spec that somebody chose (daemon.ChosenResources).
	chosen func(workspacev1alpha1.Spec) workspacev1alpha1.Resources
	// personHome is the home of the person whose own service the daemon is, empty where it is no one's.
	personHome string
	// personSession reads the variables of that person's session (hostworkspace.Config.PersonSession).
	personSession func() map[string]string
}

// unlimitedBy answers, each time it is asked, why the host sandbox's Bots
// run with no limit.
func (sb sandboxConfig) unlimitedBy() func() (string, string) {
	if limits := sb.limits; limits != nil {
		return limits.why
	}

	return func() (string, string) { return sb.unlimited, sb.unlimitedReason }
}

// engineHarnesses are the harnesses the host sandbox runs through the ACP adapter, in the order of
// the engine catalog (ADR-0226).
var engineHarnesses = []string{"codex", "opencode", "antigravity"}

// hostImages is the host sandbox's harnesses, each run from the host's own tools with no image: its
// entrypoint is that harness's adapter.
func hostImages() map[string]string {
	images := map[string]string{loginHarness: ""}
	for _, h := range engineHarnesses {
		images[h] = ""
	}

	return images
}

// hostEngines is each other harness's adapter and the person's own folder of the engine on this host,
// (Profile.HostLogin: below their home, or below their XDG_DATA_HOME for a data folder), which the records
// of earlier runs are copied from. A place without login folders is named only one that exists; one with
// them looks for it while a Bot waits. An engine that runs on a key alone is named none (bot ADR 0138). The
// daemon runs as the person (ADR 0100), so their home is its own.
func hostEngines(cfg daemonConfig) map[string]hostworkspace.Engine {
	home, err := os.UserHomeDir()
	if cfg.userLoginDir == "" {
		err = errors.New("the place names no folder of the person's")
	}
	engines := map[string]hostworkspace.Engine{}
	for _, h := range engineHarnesses {
		e := hostworkspace.Engine{Entrypoint: []string{cfg.sandbox.acpEntrypoint, h}}
		profile := hostworkspace.Profiles[h]
		if login := profile.HostLogin(home); err == nil && login != "" && !profile.KeyOnly() {
			if info, statErr := os.Stat(login); cfg.loginsDir != "" || statErr == nil && info.IsDir() {
				e.LoginDir = login
			}
		}
		engines[h] = e
	}

	return engines
}

// engineFolderVariables name to an engine a folder of its own in place of the one in the person's home.
var engineFolderVariables = []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME"}

// personsEngineFolders are the folders where the engines keep the login and the conversations of the
// person whose home is the daemon's, and those the daemon's environment names to the engines, whether
// they are there yet or not: an engine makes its own at any time, and a read-only path that shows it is
// refused before.
func personsEngineFolders() []string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil
	}
	var folders []string
	for _, profile := range hostworkspace.Profiles {
		if profile.Login != "" {
			folders = append(folders, filepath.Join(home, profile.Login), profile.HostLogin(home))
		}
	}
	for _, name := range engineFolderVariables {
		if folder := os.Getenv(name); filepath.IsAbs(folder) {
			folders = append(folders, filepath.Clean(folder))
		}
	}
	slices.Sort(folders)

	return slices.Compact(folders)
}

// garamFolders are the folders of the person's garam that no workspace is shown, there or not yet (garam
// ADR-0395): its versions and what is downloaded of them, the launcher's state with its copies of data, and
// the one folder that holds the egress gateway of every generation.
func garamFolders() []string {
	var folders []string
	if gateway := egresssocket.DefaultDir(); gateway != "" {
		folders = append(folders, gateway)
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return folders
		}
		data = filepath.Join(home, ".local", "share")
	}

	return append(folders, filepath.Join(data, "garam", "versions"), filepath.Join(data, "garam", "launcher"))
}

// hostSandboxOf reports whether the daemon links the host sandbox, and why not where it is on and
// this host cannot run it. It refuses flags that contradict each other.
func hostSandboxOf(cfg daemonConfig) (bool, string, error) {
	sb := cfg.sandbox
	switch {
	case (sb.runnerUnit == "") != (sb.runnersDir == ""):
		return false, "", errors.New("--sandbox-runner-unit and --sandbox-runners-dir are given together")
	case sb.runnerUnit != "" && !runnerUnits.MatchString(sb.runnerUnit):
		return false, "", fmt.Errorf("--sandbox-runner-unit %q is no template of a service, such as garam-bot-runner@.service", sb.runnerUnit)
	case sb.off || cfg.options.Kind != v1alpha1.PlacePC:
		return false, "", nil
	}
	if sb.limitsRequired && sb.unlimited != "" {
		return false, "no bot starts with no limit on its memory and CPU: " + sb.unlimited, nil
	}
	if why := hostSandboxMissing(sb); why != "" {
		return false, why, nil
	}
	return true, "", nil
}

// hostSandboxMissing is what this host lacks to run the host sandbox, empty where it lacks nothing
// the daemon can see before it links it: what the provider itself checks of the host, and the
// adapter.
func hostSandboxMissing(sb sandboxConfig) string {
	if err := hostworkspace.Check(sb.bwrap); err != nil {
		return err.Error()
	}
	for _, adapter := range []string{sb.entrypoint, sb.acpEntrypoint} {
		if info, err := os.Stat(adapter); err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			return fmt.Sprintf("the adapter %s is not an executable file", adapter)
		}
	}
	// One sandbox built as a workspace's is, so that a kernel or a unit that refuses it is reported
	// at the daemon's start and not at a workspace's.
	sandbox, err := hostworkspace.NewSandbox(hostworkspace.SandboxConfig{Bwrap: sb.bwrap, HelperArgs: []string{guestCommand}})
	if err != nil {
		return err.Error()
	}
	if err := sandbox.Check(); err != nil {
		return "bubblewrap cannot build the host sandbox here: " + err.Error()
	}
	return ""
}

// runnerUnits matches the names of template units of services.
var runnerUnits = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*@\.service$`)

// runnerStarter starts a workspace's runner as an instance of the unit, in place of one that is ending: the
// service manager starts none beside another. It is nil where no unit is named.
func runnerStarter(unit string) func(context.Context, string) error {
	if unit == "" {
		return nil
	}

	return func(ctx context.Context, id string) error {
		name := strings.Replace(unit, "@", "@"+id, 1)
		out, err := exec.CommandContext(ctx, "systemctl", "--user", "restart", "--", name).CombinedOutput() //nolint:gosec // the unit is the daemon's flag
		if err != nil {
			return fmt.Errorf("systemctl --user restart %s: %w: %s", name, err, bytes.TrimSpace(out))
		}

		return nil
	}
}

// staysOn reports whether the daemon that the unit of the file starts next takes over the workspaces that run:
// one of a package that was put back to before the runners would start each a second time.
func staysOn(unitFile string) bool {
	if unitFile == "" {
		return true
	}
	unit, err := os.ReadFile(unitFile) //nolint:gosec // the daemon's flag names it

	return err == nil && bytes.Contains(unit, []byte(" --sandbox-runner-unit="))
}

// loginless is why the host sandbox's Bots with no model key wait at a PC with no login folders, and
// empty where it has them: their workspaces have no login to find.
func loginless(cfg daemonConfig) string {
	if cfg.options.Kind != v1alpha1.PlacePC || cfg.loginsDir != "" {
		return ""
	}

	return "this place keeps no login folders: a Bot that was given no model key waits; a place that shares its socket keeps them where --login-uid names the login's owner and --user-login-dir or --claude-accounts-dir what its Bots ran on before"
}

// loginFolders names the place's login folders (bot ADR 0109), logins/ in its state folder, at a PC whose
// login has an owner to sign in: the person's own service (personsOwn), and one that shares its socket
// where its flags name what an earlier daemon ran the Bots on. Such a place that names nothing ran no Bot
// on a login, and goes on so. Only the host sandbox runs a Bot on them.
func loginFolders(cfg daemonConfig) daemonConfig {
	shared := cfg.socketGroup >= 0 || cfg.admitDir != ""
	named := cfg.userLoginDir != "" || cfg.claudeAccountsDir != ""
	if cfg.options.Kind != v1alpha1.PlacePC || cfg.sandbox.off || len(cfg.loginUIDs) == 0 || shared && !named || !filepath.IsAbs(cfg.options.StateDir) {
		return cfg
	}
	cfg.loginsDir = filepath.Join(cfg.options.StateDir, "logins")

	return cfg
}

// personsOwn fills in what the person's own service leaves unnamed (ADR 0100): a PC's daemon whose
// socket is its own account's alone. That account is the place owner's, the only one the socket
// admits, and its Bots run with the person's own claude command, below their home (ADR 0099 decision
// 1). The folders an earlier daemon gave its Bots, ~/.claude and the further accounts' under the state
// folder, are named for what is brought over from them (bot ADR 0109). A uid or a folder that a flag
// names stays as given, and so does a place that shares its socket. uid is the daemon's own, the one
// the socket admits.
func personsOwn(cfg daemonConfig, uid int) daemonConfig {
	if cfg.options.Kind != v1alpha1.PlacePC || cfg.socketGroup >= 0 || cfg.admitDir != "" {
		return cfg
	}
	if own := []int{uid}; len(cfg.loginUIDs) == 0 && daemon.RefuseConnectorLoginOwner(own) == nil {
		cfg.loginUIDs = own
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return cfg
	}
	if cfg.userLoginDir == "" && cfg.claudeAccountsDir == "" {
		login := hostworkspace.Profiles[hostworkspace.ClaudeHarness].HostLogin(home)
		// Made where there is none, as an earlier daemon did: a place that names it is the person's own,
		// so hostEngines looks for the other engines' folders. One that cannot be made, such as where a
		// file has its name, is not named.
		if err := os.MkdirAll(login, 0o700); err == nil {
			cfg.userLoginDir = login
			if filepath.IsAbs(cfg.options.StateDir) {
				cfg.claudeAccountsDir = filepath.Join(cfg.options.StateDir, claudeAccounts)
			}
		}
	}
	cfg.sandbox.claudeCommand = filepath.Join(home, engineprograms.ClaudeInstalled)
	cfg.sandbox.opencodeCommand = filepath.Join(home, engineprograms.OpencodeInstalled)
	cfg.sandbox.personHome = home
	cfg.sandbox.personSession = personsSession(showEnvironment, os.LookupEnv)

	return cfg
}

// claudeAccounts is the folder of the whole Claude Code folders of further accounts below the state folder of the person's
// own service.
const claudeAccounts = "claude-accounts"

// hostSandboxConfig is the configuration of a host sandbox provider of the place.
func hostSandboxConfig(cfg daemonConfig, place string, network bool) hostworkspace.Config {
	sb := cfg.sandbox
	var loginStops func(bot string)
	if cfg.loginsDir != "" {
		loginStops = func(bot string) {
			if err := daemon.LoginStops(cfg.options.StateDir, bot); err != nil {
				cfg.options.Logger.Error("a task cut short by its login may be run again", "bot", bot, "error", err)
			}
		}
	}
	var owner func(harness, account string) string
	if cfg.loginsDir != "" {
		// What the store knows of an account it reads from its records each time, so this one answers as the
		// daemon's own does.
		owner = accounts.Open(nil).WithLogins(daemon.AccountsDir(cfg.options.StateDir), cfg.loginsDir).Owner
	}
	var ceilings func() hostworkspace.Limits
	var limitUnit func(context.Context, string, hostworkspace.Bound) error
	if sb.limits != nil {
		ceilings, limitUnit = sb.limits.current, sb.limits.holdUnit
	}

	hidden := append(personsEngineFolders(), garamFolders()...)
	var fetched func(program string) (string, string)
	if sb.engines != nil {
		hidden, fetched = append(hidden, sb.enginesDir), sb.engines.Program
	}

	return hostworkspace.Config{
		Fetched:         fetched,
		Place:           place,
		StateDir:        filepath.Join(cfg.options.StateDir, hostProvider),
		RuntimeDir:      sb.runtimeDir,
		Bwrap:           sb.bwrap,
		HelperArgs:      []string{guestCommand},
		RunnerArgs:      []string{runnerCommand},
		StartRunner:     runnerStarter(sb.runnerUnit),
		StaysOn:         func() bool { return staysOn(sb.daemonUnitFile) },
		RunnersDir:      sb.runnersDir,
		RunnerVersion:   version,
		Before:          cfg.launched.runs,
		Entrypoint:      []string{sb.entrypoint},
		Engines:         hostEngines(cfg),
		ReadOnly:        sb.readOnly,
		Hidden:          hidden,
		PublicNetwork:   network,
		EgressGateway:   egressGatewayOf(cfg),
		LoginDir:        cfg.userLoginDir,
		ClaudeAccounts:  cfg.claudeAccountsDir,
		PersonHome:      sb.personHome,
		PersonSession:   sb.personSession,
		Logins:          cfg.loginsDir,
		AccountOwner:    owner,
		LoginStops:      loginStops,
		ClaudeCommand:   sb.claudeCommand,
		OpencodeCommand: sb.opencodeCommand,
		Unisolates:      unisolatesOf(cfg),
		Limits:          ceilings,
		Room:            sb.room,
		Chosen:          sb.chosen,
		LimitUnit:       limitUnit,
		LimitsRequired:  sb.limitsRequired,
		Logger:          cfg.options.Logger,
		Progress:        cfg.progress,
	}
}

// linkHostSandbox links the host sandbox provider for the place, and the one whose workspaces send
// nothing out beside it where the place's network is on: a workspace whose spec has no egress rule
// reaches every public address where the place's network is on, so a Bot that declares no
// permissions.egress has its workspace from the other, as with the container provider.
func linkHostSandbox(cfg daemonConfig, place string) (daemon.WorkspaceProvider, func() error, error) {
	sb := cfg.sandbox
	link := func(place string, network bool) (*hostworkspace.Provider, error) {
		return hostworkspace.New(hostSandboxConfig(cfg, place, network))
	}
	provider, err := link(place, cfg.workspaceNetwork)
	if err != nil {
		return daemon.WorkspaceProvider{}, nil, fmt.Errorf("link the host sandbox: %w", err)
	}
	linked := daemon.WorkspaceProvider{Name: hostProvider, Provider: provider, Images: hostImages(), EgressGateway: egressGatewayOf(cfg), Unisolates: unisolatesOf(cfg) != nil, Loginless: cfg.loginsDir == "", Unlimited: sb.unlimitedBy()}
	if cfg.workspaceNetwork {
		isolated, err := link(place+isolatedPlaceSuffix, false)
		if err != nil {
			return daemon.WorkspaceProvider{}, nil, errors.Join(fmt.Errorf("link the host sandbox with no network: %w", err), provider.Close())
		}
		linked.Isolated = isolated
		if linked.Logins, linked.Guard, err = loginMoves(cfg, provider, isolated); err != nil {
			return daemon.WorkspaceProvider{}, nil, errors.Join(err, isolated.Close(), provider.Close())
		}
		// Closing leaves the workspaces whose runners are units to the daemon's next start, and ends every
		// other one's process.
		return linked, func() error {
			return errors.Join(closeMoves(linked), isolated.Close(), provider.Close())
		}, nil
	}
	if linked.Logins, linked.Guard, err = loginMoves(cfg, provider, nil); err != nil {
		return daemon.WorkspaceProvider{}, nil, errors.Join(err, provider.Close())
	}
	return linked, func() error { return errors.Join(closeMoves(linked), provider.Close()) }, nil
}

// loginMoves brings the place to its login folders and guards them, and is nil where it has none. isolated is nil
// where the place's network is off.
func loginMoves(cfg daemonConfig, provider, isolated *hostworkspace.Provider) (*daemon.LoginMoves, *daemon.LoginGuard, error) {
	if cfg.loginsDir == "" {
		return nil, nil, nil
	}
	own := map[string]string{hostworkspace.ClaudeHarness: cfg.userLoginDir}
	for harness, engine := range hostEngines(cfg) {
		own[harness] = engine.LoginDir
	}
	// A person may keep their own folder elsewhere behind a link, which reading the records follows
	// nowhere else.
	for _, harness := range []string{hostworkspace.ClaudeHarness, "codex"} {
		if real, err := filepath.EvalSymlinks(own[harness]); own[harness] != "" && err == nil {
			own[harness] = real
		}
	}
	opts := daemon.LoginMovesOptions{
		StateDir: cfg.options.StateDir, Accounts: cfg.options.Accounts, Whole: cfg.claudeAccountsDir,
		Own: own, Provider: provider, Logger: cfg.options.Logger,
	}
	if isolated != nil {
		opts.Isolated = isolated
	}
	moves, err := daemon.NewLoginMoves(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("bring the place to its login folders: %w", err)
	}
	engines := &loginrun.Engines{Provider: provider, Isolated: isolated}
	guard, err := daemon.NewLoginGuard(daemon.LoginGuardOptions{
		StateDir: cfg.options.StateDir, Engine: engines,
		Held: moves.Held, Logger: cfg.options.Logger,
	})
	if err != nil {
		return nil, nil, errors.Join(err, moves.Close())
	}
	provider.AdmitLogins(guard.Admit)
	provider.AdmitConfined(engines.AdmitConfined)
	if isolated != nil {
		isolated.AdmitLogins(guard.Admit)
		isolated.AdmitConfined(engines.AdmitConfined)
	}

	return moves, guard, nil
}

func closeMoves(linked daemon.WorkspaceProvider) error {
	if linked.Logins == nil {
		return nil
	}

	return errors.Join(linked.Guard.Close(), linked.Logins.Close())
}

// egressGatewayOf is the folder of the PC's egress gateway the host sandbox forwards a Bot's
// destinations to: --egress-gateway-dir, or at a PC egresssocket.DefaultDir(), and none elsewhere.
func egressGatewayOf(cfg daemonConfig) string {
	if cfg.options.Kind != v1alpha1.PlacePC {
		return ""
	}
	if cfg.egressGatewayDir != "" {
		return cfg.egressGatewayDir
	}

	return egresssocket.DefaultDir()
}

// unisolatesOf is how the host sandbox learns which Bots run with none, nil where no Bot does: where the
// place turns no isolation off, and where it fetches engines, which a Bot with no sandbox could rewrite.
func unisolatesOf(cfg daemonConfig) func(uid string) bool {
	if cfg.options.IsolationRefused {
		return nil
	}
	return cfg.options.Unisolates
}

// enginesOf is what fetches the engines into the folder cfg names, nil where it names none. The engines
// run in the host sandbox alone, so a daemon with none is refused the folder.
func enginesOf(cfg daemonConfig) (*engines.Manager, error) {
	sb := cfg.sandbox
	if sb.enginesDir == "" {
		return nil, nil
	}
	if sb.off {
		return nil, errors.New("--engines-dir needs the host sandbox, which --no-host-sandbox turns off")
	}
	if !filepath.IsAbs(sb.enginesDir) || filepath.Clean(sb.enginesDir) != sb.enginesDir || sb.enginesDir == "/" {
		return nil, fmt.Errorf("--engines-dir %q is not a clean absolute path below the root", sb.enginesDir)
	}
	// What is installed is not hashed again, so no Bot may write where it lies.
	written := []string{filepath.Join(cfg.options.StateDir, hostProvider), cfg.loginsDir, cfg.userLoginDir, sb.runtimeDir, sb.runnersDir}
	for _, dir := range written {
		if dir == "" {
			continue
		}
		// As written and by where the links lead.
		for _, pair := range [][2]string{{dir, sb.enginesDir}, {resolved(dir), resolved(sb.enginesDir)}} {
			if holds(pair[0], pair[1]) || holds(pair[1], pair[0]) {
				return nil, fmt.Errorf("--engines-dir %q holds or lies in %q, which a Bot writes", sb.enginesDir, dir)
			}
		}
	}
	if err := checkEnginesDir(sb.enginesDir); err != nil {
		return nil, err
	}
	list := sb.engineList
	if list == nil {
		embedded, err := engines.Embedded()
		if err != nil {
			return nil, err
		}
		list = &embedded
	}

	return engines.New(engines.Options{Dir: sb.enginesDir, List: *list, Arch: runtime.GOARCH, Client: sb.engineClient}), nil
}

// checkEnginesDir refuses a folder that is there and is not the daemon's own, or that others write.
func checkEnginesDir(dir string) error {
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("--engines-dir: %w", err)
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(owner.Uid) != os.Geteuid() || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("--engines-dir %q is not a folder of the daemon's own that no one else writes", dir)
	}
	return nil
}

// resolved is path with the links of as much of it as there is followed.
func resolved(path string) string {
	var rest []string
	for at := path; ; at = filepath.Dir(at) {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(append([]string{real}, rest...)...)
		}
		if at == filepath.Dir(at) {
			return path
		}
		rest = append([]string{filepath.Base(at)}, rest...)
	}
}

// holds reports whether path is dir or lies in it.
func holds(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)

	return err == nil && (rel == "." || filepath.IsLocal(rel))
}
