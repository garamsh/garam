package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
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
	// developerMode runs the host sandbox's workspaces with no sandbox (ADR 0220 decision 4).
	developerMode bool
	// claudeCommand is the person's own claude command, which a claude-code workspace runs where the
	// system's paths hold none (ADR 0099 decision 1); empty, a workspace runs the system's alone.
	claudeCommand string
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

// hostEngines is each other harness's adapter and, where the place runs on the person's own login
// (--user-login-dir), the engine's login folder on this host that its Profile names, where it
// exists (Profile.HostLogin: below their home, or below their XDG_DATA_HOME for a data folder): a workspace of the engine binds it read-write and renews the login there (ADR 0099). Where
// the place has login folders the folder is named though it is not there, and looked for while a Bot
// waits: opencode runs on it, and of another engine only the records are taken (bot ADR 0109). The
// daemon runs as the person (ADR 0100), so their home is its own.
func hostEngines(cfg daemonConfig) map[string]hostworkspace.Engine {
	home, err := os.UserHomeDir()
	if cfg.userLoginDir == "" {
		err = errors.New("the place runs on no login of the person's")
	}
	engines := map[string]hostworkspace.Engine{}
	for _, h := range engineHarnesses {
		e := hostworkspace.Engine{Entrypoint: []string{cfg.sandbox.acpEntrypoint, h}}
		if login := hostworkspace.Profiles[h].HostLogin(home); err == nil && login != "" {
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

// hostSandboxOf reports whether the daemon links the host sandbox, and why not where it is on and
// this host cannot run it. It refuses flags that contradict each other.
func hostSandboxOf(cfg daemonConfig) (bool, string, error) {
	sb := cfg.sandbox
	switch {
	case sb.developerMode && sb.off:
		return false, "", errors.New("--sandbox-developer-mode runs the host sandbox's workspaces, which --no-host-sandbox turns off")
	case sb.developerMode && cfg.options.Kind != v1alpha1.PlacePC:
		return false, "", errors.New("--sandbox-developer-mode is a pc's alone")
	case sb.off || cfg.options.Kind != v1alpha1.PlacePC:
		return false, "", nil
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

// loginless is why the host sandbox's Bots on the person's own login are refused their sessions at
// a PC whose daemon has no Claude login, and empty where it has one: their workspaces have no
// login to find, and the adapter's refusal, which names that, reaches no log line.
func loginless(cfg daemonConfig) string {
	if cfg.options.Kind != v1alpha1.PlacePC || cfg.userLoginDir != "" || cfg.claudeAccountsDir != "" {
		return ""
	}

	return "no Claude login is found in the person's home, and none is named by --user-login-dir or --claude-accounts-dir: a Bot on the person's own login is refused its session until the daemon starts with one"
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
// admits, and its Bots run on the person's own Claude login and with their own claude command, as
// Claude Code keeps them below their home (ADR 0099 decision 1). The login folder is made where the
// person has not signed in yet, and the further accounts are kept under the state folder, so that
// the place runs Claude Code's sign-in in either (ADR 0077). A uid, a login folder or a folder of
// accounts that a flag names stays as given, and so does a place that shares its socket. uid is the
// daemon's own, the one the socket admits.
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
		// A folder that cannot be made, such as where a file has its name, leaves the place with no
		// login, which loginless says.
		if err := os.MkdirAll(login, 0o700); err == nil {
			cfg.userLoginDir = login
			if filepath.IsAbs(cfg.options.StateDir) {
				cfg.claudeAccountsDir = filepath.Join(cfg.options.StateDir, claudeAccounts)
			}
		}
	}
	cfg.sandbox.claudeCommand = filepath.Join(home, claudeInstalled)

	return cfg
}

// claudeAccounts is the folder of further Claude accounts below the state folder of the person's
// own service.
const claudeAccounts = "claude-accounts"

// claudeProgram is the claude command the daemon signs in with: the one on its PATH, or where there
// is none the person's own, which a user unit's PATH does not reach.
func claudeProgram(own string) string {
	if _, err := exec.LookPath("claude"); err != nil {
		return own
	}

	return "claude"
}

// claudeInstalled is the link Claude Code's installer makes to the person's claude, below their home.
const claudeInstalled = ".local/bin/claude"

// linkHostSandbox links the host sandbox provider for the place, and the one whose workspaces send
// nothing out beside it where the place's network is on: a workspace whose spec has no egress rule
// reaches every public address where the place's network is on, so a Bot that declares no
// permissions.egress has its workspace from the other, as with the container provider. Developer
// mode links the one, which runs no proxy.
func linkHostSandbox(cfg daemonConfig, place string) (daemon.WorkspaceProvider, func() error, error) {
	sb := cfg.sandbox
	if sb.developerMode {
		cfg.options.Logger.Warn("developer mode is on: the host sandbox's workspaces run on the host with no sandbox, every file and address the daemon's account reaches open to them")
	}
	var loginStops func(bot string)
	if cfg.loginsDir != "" {
		loginStops = func(bot string) {
			if err := daemon.LoginStops(cfg.options.StateDir, bot); err != nil {
				cfg.options.Logger.Error("a task cut short by its login may be run again", "bot", bot, "error", err)
			}
		}
	}
	var hidden []string
	if cfg.loginsDir != "" {
		hidden = personsEngineFolders()
	}
	link := func(place string, network bool) (*hostworkspace.Provider, error) {
		return hostworkspace.New(hostworkspace.Config{
			Place:          place,
			StateDir:       filepath.Join(cfg.options.StateDir, hostProvider),
			RuntimeDir:     sb.runtimeDir,
			Bwrap:          sb.bwrap,
			HelperArgs:     []string{guestCommand},
			Entrypoint:     []string{sb.entrypoint},
			Engines:        hostEngines(cfg),
			ReadOnly:       sb.readOnly,
			Hidden:         hidden,
			PublicNetwork:  network,
			EgressGateway:  egressGatewayOf(cfg),
			LoginDir:       cfg.userLoginDir,
			ClaudeAccounts: cfg.claudeAccountsDir,
			Logins:         cfg.loginsDir,
			LoginStops:     loginStops,
			ClaudeCommand:  sb.claudeCommand,
			Unsandboxed:    sb.developerMode,
			Logger:         cfg.options.Logger,
		})
	}
	provider, err := link(place, cfg.workspaceNetwork && !sb.developerMode)
	if err != nil {
		return daemon.WorkspaceProvider{}, nil, fmt.Errorf("link the host sandbox: %w", err)
	}
	linked := daemon.WorkspaceProvider{Name: hostProvider, Provider: provider, Images: hostImages(), EgressGateway: egressGatewayOf(cfg), Unsandboxed: sb.developerMode}
	if cfg.workspaceNetwork && !sb.developerMode {
		isolated, err := link(place+isolatedPlaceSuffix, false)
		if err != nil {
			return daemon.WorkspaceProvider{}, nil, errors.Join(fmt.Errorf("link the host sandbox with no network: %w", err), provider.Close())
		}
		linked.Isolated = isolated
		if linked.Logins, linked.Guard, err = loginMoves(cfg, provider, isolated); err != nil {
			return daemon.WorkspaceProvider{}, nil, errors.Join(err, isolated.Close(), provider.Close())
		}
		// Closing ends every workspace's process; each recorded as running starts again with the
		// daemon's next start.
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
	guard, err := daemon.NewLoginGuard(daemon.LoginGuardOptions{
		StateDir: cfg.options.StateDir, Engine: &loginrun.Engines{Provider: provider, Isolated: isolated},
		Held: moves.Held, Logger: cfg.options.Logger,
	})
	if err != nil {
		return nil, nil, errors.Join(err, moves.Close())
	}
	provider.AdmitLogins(guard.Admit)
	if isolated != nil {
		isolated.AdmitLogins(guard.Admit)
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
