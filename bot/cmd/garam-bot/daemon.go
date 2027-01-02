package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/internal/isolation"
	"github.com/garamsh/garam/bot/internal/pcaddress"
	"github.com/garamsh/garam/bot/internal/pcdisk"
	"github.com/garamsh/garam/bot/pkg/containerworkspace"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// daemonConfig is what the daemon subcommand's flags set.
type daemonConfig struct {
	// The flags of the developer mode that is gone, taken and only logged.
	oldModeFlag     bool
	oldModeFileFlag string
	// botsSlice is the slice the person named for the Bots' units.
	botsSlice   string
	options     daemon.Options
	apiSocket   string
	socketGroup int
	admitUIDs   []int
	admitDir    string
	hostDir     string
	// The directory each workspace's tool sockets are made under, none where empty (ADR 0063).
	toolSocketDir string
	// The host sandbox, linked at a PC by default (ADR 0220).
	sandbox sandboxConfig
	// The container provider the daemon links: none where all are unset.
	containerHost   string
	helperImage     string
	workspaceImages map[string]string
	// Off unless the place's operator turns it on (ADR 0055).
	workspaceNetwork bool
	// The PC's own Claude Code configuration folder, which every Bot was shown before the login folders
	// and its records are copied from (bot ADR 0109). It is shown to no workspace.
	userLoginDir string
	// The host folder of the whole Claude Code folders an earlier daemon kept, one for each further
	// account, which are taken over to login folders (bot ADR 0109); it needs no userLoginDir.
	claudeAccountsDir string
	// The folder of the engine accounts' login folders, below the state folder, which turns the place to
	// them (bot ADR 0109). Empty, no Bot of the place has a login. No flag sets it (loginFolders).
	loginsDir string
	// The folder of the PC's egress gateway, which the desktop app runs (bot ADR 0096 decision 5);
	// at a PC, empty is egresssocket.DefaultDir().
	egressGatewayDir string
	// The uids the place names as its login's (T-5); none, no peer reaches a login.
	loginUIDs []int
	// The browser target's signed pin and where its build is kept (bot ADR 0106 decision 4).
	browser browserConfig
	// progress is told of each step of the start that is finished. No flag sets it (runDaemon).
	progress func()
	// launched is what garam's launcher said of this run (runDaemon).
	launched *launched
}

// loginHarness is the one harness whose workspaces get the user's login folder, which holds a
// Claude Code login.
const loginHarness = "claude-code"

// newDaemonCommand returns the "garam-bot daemon" subcommand: it serves one place's local API,
// interface 12, on its socket (ADR 0051).
func newDaemonCommand() *cobra.Command { return daemonCommand(&daemonConfig{}) }

// daemonCommand is newDaemonCommand, which reads its flags into cfg.
func daemonCommand(cfg *daemonConfig) *cobra.Command {
	command := &cobra.Command{
		Use:   "daemon",
		Short: "Serve one place's local API on its socket, and run its Bots in one host child \"garam-bot run\"",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(command.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			cfg.options.Logger = slog.New(slog.NewJSONHandler(os.Stderr, nil))
			return runDaemon(ctx, *cfg)
		},
	}
	flags := command.Flags()
	paths := defaultDaemonPaths()
	flags.StringVar(&cfg.apiSocket, "api-socket", filepath.Join(paths.runtime, v1alpha1.SocketName), "the socket the local API is served on (T-2); by default in $XDG_RUNTIME_DIR/garam-bot where the environment names XDG_RUNTIME_DIR, as a person's own service's does (ADR 0100)")
	flags.IntVar(&cfg.socketGroup, "socket-group", -1, "the group the socket is shared with, mode 0660; unset, the socket is the daemon's account's alone, mode 0600 (T-3)")
	flags.IntSliceVar(&cfg.admitUIDs, "admit-uid", nil, "a uid admitted to the socket besides the daemon's own, repeated for each (T-4)")
	flags.StringVar(&cfg.admitDir, "admit-dir", "", "a directory of one file per admitted uid, named by the uid, read again every second; each such uid is also let reach the socket by a POSIX ACL (T-3, T-4)")
	flags.StringVar(&cfg.options.StateDir, "state-dir", paths.state, "the directory what the place keeps across a restart is written to, the daemon's account's alone, mode 0700 (DMN-4); by default $XDG_STATE_HOME/garam-bot where the environment names XDG_RUNTIME_DIR (ADR 0100)")
	flags.StringVar(&cfg.options.DeclarationsDir, "declarations-dir", "/etc/garam-bot-daemon/declarations", "the directory of declaration files, one object each, read again as it changes (DMN-5)")
	flags.StringVar(&cfg.options.BindingsDir, "bindings-dir", "/etc/garam-bot-daemon/bindings", "the directory of binding files, one JSON binding each, read again as it changes (BIND-3)")
	flags.StringVar(&cfg.options.Namespace, "namespace", "default", "the one namespace the place holds (OBJ-1)")
	flags.StringVar(&cfg.options.Kind, "kind", v1alpha1.PlacePC, "the place's kind: pc (PLACE-1)")
	flags.StringVar(&cfg.hostDir, "host-dir", filepath.Join(paths.runtime, "host"), "the directory of the host child's files: the trust and credential it reaches the daemon with, and its status; the daemon's account's alone")
	flags.StringVar(&cfg.toolSocketDir, "tool-socket-dir", filepath.Join(paths.runtime, "tools"), "the directory the daemon makes each workspace's tool sockets under, a directory each that the workspace binds at /run/garam-tools, where its Bot reaches its controller-mode tools; empty, a Bot reaches none")
	flags.StringVar(&cfg.containerHost, "container-host", "", "the container engine's socket, such as unix:///run/user/1000/podman/podman.sock, that the Bots' workspaces run on")
	flags.StringVar(&cfg.helperImage, "workspace-helper-image", "", "the workspace file helper's image, repository@sha256:<digest>")
	flags.StringToStringVar(&cfg.workspaceImages, "workspace-image", nil, "the image of a harness's workspaces, harness=image, repeated for each; with --container-host and --workspace-helper-image, or none of the three, and then the daemon serves no workspaces")

	flags.StringVar(&cfg.options.DefaultProvider, "workspace-provider", hostProvider, "the provider a new Bot's workspace is made at where nothing names one: "+hostProvider+" or "+containerProvider)
	flags.BoolVar(&cfg.sandbox.off, "no-host-sandbox", false, "link no host sandbox: at a pc the daemon runs a Bot's workspace on the host in a bubblewrap and Landlock sandbox, provider "+hostProvider+", unless this is given")
	flags.StringVar(&cfg.sandbox.entrypoint, "sandbox-entrypoint", installedBeside(defaultSandboxEntrypoint), "the claude-code adapter each host sandbox workspace starts, which runs the claude command it finds on the host")
	flags.StringVar(&cfg.sandbox.acpEntrypoint, "sandbox-acp-entrypoint", installedBeside(defaultSandboxACPEntrypoint), "the ACP adapter each host sandbox workspace of the codex, opencode and antigravity harnesses starts, run with the harness's name")
	flags.StringVar(&cfg.sandbox.bwrap, "sandbox-bwrap", "", "the bubblewrap program the host sandbox runs, such as /usr/lib/garam/bwrap, the copy the .deb's AppArmor profile is attached to (garam ADR 0361); empty, bwrap is looked up on PATH")
	flags.StringSliceVar(&cfg.sandbox.readOnly, "sandbox-read-only", nil, "a host path each host sandbox workspace sees read-only at the same path beside the system's, such as the folder claude is installed in, repeated for each")
	flags.StringVar(&cfg.botsSlice, "bots-slice", "", "a slice of your own service manager that the Bots' units stand under, as work.slice, their own limit staying theirs (garam ADR-0469); garam sets nothing of that slice; empty, or not a slice's name, is garam-bots.slice")
	flags.StringVar(&cfg.sandbox.enginesDir, "engines-dir", "", "the folder the engines are fetched to from their makers when the place's owner asks, and the only one they are looked for in, as on macOS, whose Linux has none (garam ADR-0502); empty, none is fetched and a Bot runs the PC's own")
	flags.StringVar(&cfg.sandbox.runtimeDir, "sandbox-runtime-dir", filepath.Join(paths.runtime, "sandbox"), "the folder of the host sandbox's sockets, the daemon's account's alone, short enough for a socket's path")
	flags.StringVar(&cfg.sandbox.runnerUnit, "sandbox-runner-unit", "", "the template unit of the person's service manager, such as garam-bot-runner@.service, that runs \"garam-bot workspace-runner\" on the folder of --sandbox-runners-dir its instance names: each host sandbox workspace then outlives the daemon, which takes it over at its next start (garam ADR-0395); empty, each ends with the daemon")
	flags.StringVar(&cfg.sandbox.runnersDir, "sandbox-runners-dir", "", "the folder of the host sandbox's runners, given with --sandbox-runner-unit: the daemon's account's alone, short enough for a socket's path, and none that ends with the daemon, as its runtime folder does")
	flags.StringVar(&cfg.sandbox.daemonUnitFile, "daemon-unit-file", "", "the file of the unit that starts the daemon, which a package replaces: where it gives no --sandbox-runner-unit as the daemon stops, the next daemon takes no workspace over, and each ends before this one does; empty, each is left to it")
	// Developer mode is gone (garam ADR-0451 decision 26). Its flags are still taken, so that a daemon
	// given one still starts.
	flags.StringVar(&cfg.oldModeFileFlag, "developer-mode-file", "", "ignored: developer mode is gone")
	flags.BoolVar(&cfg.oldModeFlag, "sandbox-developer-mode", false, "ignored: developer mode is gone")
	flags.BoolVar(&cfg.workspaceNetwork, "workspace-network", false, "give each workspace made from then on the public IPv4 internet, and no private, link-local or host address; off, a workspace has no network")
	flags.StringVar(&cfg.claudeAccountsDir, "claude-accounts-dir", "", "the folder where an earlier daemon kept a whole Claude Code folder for each further account; its accounts and their logins are taken over to login folders, and no workspace is shown it (bot ADR 0109); needs no --user-login-dir")
	flags.StringVar(&cfg.egressGatewayDir, "egress-gateway-dir", "", "the folder of the PC's egress gateway, sluice run by the desktop app: a host sandbox workspace sends each destination the gateway serves for its Bot through the Bot's socket there (bot ADR 0096); at a pc, empty is $XDG_STATE_HOME/garam/egress; only at a pc")
	flags.StringVar(&cfg.userLoginDir, "user-login-dir", "", "the Claude Code configuration folder an earlier daemon gave the Bots, whose records of their runs are copied from it; no workspace is shown it and no login in it is used (bot ADR 0109); only at a pc; unset, a daemon whose socket is its account's alone takes the person's own ~/.claude where no --claude-accounts-dir is given")
	flags.IntSliceVar(&cfg.loginUIDs, "login-uid", nil, "a uid the place names as its login's, repeated for each (T-5); a login is served to these uids alone, and the connector's own uid is refused; unset, a daemon whose socket is its account's alone takes its own uid (ADR 0100)")

	flags.StringVar(&cfg.browser.pinURL, "browser-pin-url", defaultBrowserPinURL, "the address of browser-pin.json in garam's release storage, whose signature is at the same address plus .sig; the daemon reads it daily while a Bot declares an enabled browser target and installs the chrome-headless-shell it names (bot ADR 0106); empty, it reads none and a browser target has no browser")
	flags.StringVar(&cfg.browser.keysFile, "browser-pin-keys", defaultBrowserPinKeys, "the file of armored OpenPGP public keys, the garam packages key, a pin's signature must be one of; where it is missing the daemon reads no pin")
	flags.StringVar(&cfg.browser.dir, "browser-dir", filepath.Join(paths.state, "browser"), "the folder the browser is unpacked under and the pin last read is kept in, the daemon's account's alone")

	return command
}

// cutOffRetry is how long the daemon waits before it asks an engine that did not answer again.
const cutOffRetry = time.Second

// cutOff stops what the place has since turned off, its workspaces' networks and login folder,
// asking until the engine has answered or ctx ends: the daemon serves its Bots whether or not the
// engine is up yet.
func cutOff(ctx context.Context, provider *containerworkspace.Provider, logger *slog.Logger) {
	for {
		err := errors.Join(provider.CutOffNetworks(ctx), provider.CutOffLogins(ctx))
		if err == nil || ctx.Err() != nil {
			return
		}
		logger.Warn("cut off what the place has turned off", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(cutOffRetry):
		}
	}
}

// checkUserLoginDir refuses --user-login-dir where the place is not a PC, since a subscription login
// was never accepted elsewhere (interface 2's MODEL-1).
func checkUserLoginDir(cfg daemonConfig) error {
	if cfg.userLoginDir != "" && cfg.options.Kind != v1alpha1.PlacePC {
		return errors.New("--user-login-dir is a pc's alone")
	}

	return nil
}

// containerProvider is the name of the container provider, as a WorkspaceClass names it.
const containerProvider = "container"

// containerSet counts the container provider's flags given.
func containerSet(cfg daemonConfig) int {
	set := 0
	for _, given := range []bool{cfg.containerHost != "", cfg.helperImage != "", len(cfg.workspaceImages) > 0} {
		if given {
			set++
		}
	}
	return set
}

// workspacesOf links the providers cfg's flags name for the place: the host sandbox at a PC unless

// programsInUse are the fetched files the runs of workspaces that go on were given, and false while one of
// them cannot tell its own.
func programsInUse(workspaces []daemon.WorkspaceProvider) ([]string, bool) {
	var files []string
	told := true
	for _, w := range workspaces {
		for _, p := range []workspace.Provider{w.Provider, w.Isolated} {
			if held, ok := p.(interface{ ProgramsInUse() ([]string, bool) }); ok {
				given, all := held.ProgramsInUse()
				files, told = append(files, given...), told && all
			}
		}
	}
	return files, told
}

// isolationRound is how often the daemon looks for a Bot whose isolation was turned on again.
const isolationRound = 2 * time.Second

// holdIsolation ends, until ctx is done, what a workspace with no sandbox runs for a Bot that unisolated
// no longer names (garam ADR-0451 decision 22): turning isolation on ends it at once, and nothing else
// reaches a run already going.
func holdIsolation(ctx context.Context, workspaces []daemon.WorkspaceProvider, unisolated func(uid string) bool, every time.Duration, logger *slog.Logger) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		for _, w := range workspaces {
			for _, p := range []workspace.Provider{w.Provider, w.Isolated} {
				if isolator, ok := p.(interface{ Isolate(func(string) bool) error }); ok {
					if err := isolator.Isolate(unisolated); err != nil {
						logger.Error("a workspace with no sandbox was not ended", "error", err)
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// workspacesOf links the providers cfg's flags name for the place: the host sandbox at a PC unless
// it is turned off or cannot run there, and the container provider where its flags are given. It
// cuts off, until closed, what the container provider holds of a network or login folder the place
// has turned off. unlinked names the host sandbox's reason where it is on and could not be linked.
func workspacesOf(ctx context.Context, cfg daemonConfig, place string) (linked []daemon.WorkspaceProvider, closeAll func() error, unlinked string, err error) {
	set := containerSet(cfg)
	if err := checkUserLoginDir(cfg); err != nil {
		return nil, nil, "", err
	}
	if set != 0 && set != 3 {
		return nil, nil, "", errors.New("--container-host, --workspace-helper-image and --workspace-image are set together")
	}
	if set != 0 && pcaddress.FromEnvironment().Set() {
		return nil, nil, "", errors.New("--container-host is not for a Linux of garam's own on a PC, whose containers' filter does not know the PC's addresses: its Bots work in the host sandbox")
	}
	sandbox, why, err := hostSandboxOf(cfg)
	if err != nil {
		return nil, nil, "", err
	}
	if why != "" {
		cfg.options.Logger.Warn("the host sandbox is not linked; a Bot whose class names it has no workspace", "error", why)
	}
	if set == 0 && !sandbox && cfg.workspaceNetwork {
		return nil, nil, "", errors.New("--workspace-network needs a workspace provider: the host sandbox, or --container-host, --workspace-helper-image and --workspace-image")
	}
	var closers []func() error
	closeAll = func() error {
		var errs []error
		for _, c := range slices.Backward(closers) {
			errs = append(errs, c())
		}
		return errors.Join(errs...)
	}
	if sandbox {
		if why := loginless(cfg); why != "" {
			cfg.options.Logger.Warn(why)
		}
		host, closeHost, err := linkHostSandbox(cfg, place)
		if err != nil {
			why = err.Error()
			cfg.options.Logger.Warn("the host sandbox is not linked; a Bot whose class names it has no workspace", "error", err)
		} else {
			linked, closers = append(linked, host), append(closers, closeHost)
		}
	}
	if set == 3 {
		container, closeContainer, err := linkContainer(ctx, cfg, place)
		if err != nil {
			return nil, nil, "", errors.Join(err, closeAll())
		}
		linked, closers = append(linked, container), append(closers, closeContainer)
	}
	return linked, closeAll, why, nil
}

// linkContainer links the container provider cfg's flags name, and the one with no network beside it
// where the place's network is on.
func linkContainer(ctx context.Context, cfg daemonConfig, place string) (daemon.WorkspaceProvider, func() error, error) {
	link := func(place string, network bool) (*containerworkspace.Provider, error) {
		return containerworkspace.New(containerConfig(cfg, place, network))
	}
	provider, err := link(place, cfg.workspaceNetwork)
	if err != nil {
		return daemon.WorkspaceProvider{}, nil, fmt.Errorf("link the container provider: %w", err)
	}
	linked := []*containerworkspace.Provider{provider}
	workspaces := daemon.WorkspaceProvider{Name: containerProvider, Provider: provider, Images: cfg.workspaceImages}
	// With the network on, a Bot that declares no permissions.egress has its workspace from a provider
	// beside the first whose network is off: the engine takes the network off a workspace of the
	// place alone, and the place's network reaches a Bot only where it declares egress.
	if cfg.workspaceNetwork {
		isolated, err := link(place+isolatedPlaceSuffix, false)
		if err != nil {
			return daemon.WorkspaceProvider{}, nil, errors.Join(fmt.Errorf("link the container provider with no network: %w", err), provider.Close())
		}
		linked = append(linked, isolated)
		workspaces.Isolated = isolated
	}
	ctx, cancel := context.WithCancel(ctx)
	var done sync.WaitGroup
	for _, p := range linked {
		done.Go(func() { cutOff(ctx, p, cfg.options.Logger) })
	}
	closeProvider := func() error {
		cancel()
		done.Wait()
		var errs []error
		for _, p := range linked {
			errs = append(errs, p.Close())
		}
		return errors.Join(errs...)
	}
	return workspaces, closeProvider, nil
}

// isolatedPlaceSuffix names the place of the provider whose network is off, apart from the place's.
const isolatedPlaceSuffix = "-isolated"

// daemonOptions is the place's options from cfg: its workspace provider, and the login it keeps. A
// login the place keeps is verified at the daemon's start and checked as LOGIN-2 says.
func daemonOptions(cfg daemonConfig) (daemon.Options, error) {
	if p := cfg.options.DefaultProvider; p != "" && p != hostProvider && p != containerProvider {
		return daemon.Options{}, fmt.Errorf("--workspace-provider %q: want %s or %s", p, hostProvider, containerProvider)
	}
	opts := cfg.options
	opts.Version = version
	opts.WorkspaceNetwork = cfg.workspaceNetwork
	opts.WorkspaceProviders = map[string]map[string]string{}
	if containerSet(cfg) == 3 {
		opts.WorkspaceProviders[containerProvider] = cfg.workspaceImages
	}
	opts.OpenRunsNamedLater = true
	sandbox, _, err := hostSandboxOf(cfg)
	if err != nil {
		return daemon.Options{}, err
	}
	if sandbox {
		opts.WorkspaceProviders[hostProvider] = hostImages()
		// The host sandbox shares a data volume where each workspace has an engine folder of its own.
		if cfg.loginsDir != "" {
			opts.SharingProvider = hostProvider
		}
		// The entries are of a person's account at their own PC (garam ADR-0451).
		if cfg.sandbox.personHome != "" {
			opts.Unisolates, opts.HostProvider = isolation.New(os.Getuid()).Off, hostProvider
			// The choices are still read, so that a Bot turned off before says why it does not work.
			opts.IsolationRefused = cfg.sandbox.enginesDir != ""
		}
	}
	// A login is the place owner's, and the connector that reaches everything else is refused it
	// (T-5, CLI-11).
	if err := daemon.RefuseConnectorLoginOwner(cfg.loginUIDs); err != nil {
		return daemon.Options{}, err
	}
	opts.LoginOwners = cfg.loginUIDs
	if cfg.claudeAccountsDir != "" {
		if err := checkClaudeAccountsDir(cfg.claudeAccountsDir); err != nil {
			return daemon.Options{}, err
		}
	}
	if cfg.loginsDir != "" {
		opts.Accounts = accounts.Open(nil).WithLogins(daemon.AccountsDir(opts.StateDir), cfg.loginsDir)
		if cfg.claudeAccountsDir != "" {
			if err := opts.Accounts.Adopt(cfg.claudeAccountsDir); err != nil {
				return daemon.Options{}, fmt.Errorf("take the Claude accounts over to login folders: %w", err)
			}
		}
	}
	return opts, nil
}

// runDaemon serves the place cfg names until ctx ends. The place is started before the socket is
// made, so that a client never reaches a socket whose place is not read yet. It returns once the host
// child has ended too.
func runDaemon(ctx context.Context, cfg daemonConfig) error {
	manager := newServiceManager(cfg.options.Logger)
	cfg.launched = newLaunched(cfg.options.Logger)
	defer context.AfterFunc(ctx, func() {
		cfg.launched.ends()
		manager.tell("STOPPING=1")
	})()
	cfg = loginFolders(personsOwn(cfg, os.Getuid()))
	cfg.progress = manager.progress
	if cfg.oldModeFlag || cfg.oldModeFileFlag != "" {
		cfg.options.Logger.Warn("developer mode is gone: its flag does nothing, and every bot is isolated unless its owner turned that off")
	}
	if err := ownStateDir(cfg.options.StateDir); err != nil {
		return err
	}
	opts, err := daemonOptions(cfg)
	if err != nil {
		return err
	}
	cfg.options = opts
	cfg, err = limitBots(ctx, cfg)
	if err != nil {
		return err
	}
	if cfg.sandbox.limits != nil {
		go cfg.sandbox.limits.follow(ctx)
		room := filepath.Join(cfg.sandbox.runtimeDir, roomSocket)
		if err := cfg.sandbox.limits.serveRoom(ctx, room); err != nil {
			cfg.options.Logger.Warn("the bots' commands wait for no room", "error", err)
		} else {
			cfg.sandbox.room = room
		}
	}
	if limits := cfg.sandbox.limits; limits != nil {
		cfg.options.BotsMemory = limits
	}
	cfg.progress()
	svc, err := daemon.NewService(cfg.options)
	if err != nil {
		return fmt.Errorf("start the place: %w", err)
	}
	cfg.sandbox.chosen = daemon.ChosenResources(svc)
	cfg.sandbox.engines, err = enginesOf(cfg)
	if err != nil {
		return err
	}
	var downloads *daemon.EngineDownloads
	// The providers are linked below, before anything asks.
	var linked []daemon.WorkspaceProvider
	hold := svc.SetNoRoom
	if cfg.sandbox.engines != nil {
		fetching, stopFetching := context.WithCancel(ctx)
		downloads = daemon.NewEngineDownloads(fetching, cfg.sandbox.engines, diskRefuses(pcdisk.FromEnvironment()), svc.EngineFetched, func() ([]string, bool) { return programsInUse(linked) }, cfg.options.Logger)
		defer func() {
			stopFetching()
			downloads.Wait()
		}()
		hold = func(full bool) {
			svc.SetNoRoom(full)
			downloads.NoRoom(full)
		}
	}
	// Before the host child runs, so that it is assigned no Bot where there is no room.
	followDisk(ctx, pcdisk.FromEnvironment(), diskLook, hold)
	cfg.progress()
	// Before the socket, through which a Bot could be made: only the Bots the place already holds
	// take the browser folders named after theirs.
	launcher := newBrowserLauncher(cfg)
	if err := launcher.Adopt(svc.Identities()); err != nil {
		return fmt.Errorf("take over the Bots' browser folders: %w", err)
	}
	cfg.progress()
	if cfg.admitDir != "" {
		if err := daemon.UnshareSocketDir(cfg.apiSocket, cfg.socketGroup >= 0); err != nil {
			return err
		}
	}
	listener, err := v1alpha1.Listen(cfg.apiSocket, cfg.socketGroup)
	if err != nil {
		return fmt.Errorf("make the socket %s: %w", cfg.apiSocket, err)
	}
	// Made after the socket, whose directory the default host directory is in: making that one first
	// would give the socket's the host directory's mode.
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find the host child's executable: %w", err)
	}
	workspaces, closeProvider, unlinked, err := workspacesOf(ctx, cfg, svc.Place().ID)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	linked = workspaces
	if downloads != nil {
		downloads.Resume()
	}
	cfg.progress()
	serving := make(chan daemon.HostRunner, 1)
	ctx, renewed := afterRenewals(ctx, workspaces, func(ctx context.Context) {
		select {
		case host := <-serving:
			host.FinishToolCalls(ctx)
		default: // it stops before it serves a tool
		}
	}, cfg.options.Logger)
	defer func() {
		renewed()
		_ = closeProvider()
	}()
	svc.SetAccountSwitchers(switchersOf(workspaces))
	svc.SetOpenRuns(openRunsOf(workspaces))
	for _, p := range workspaces {
		if p.Guard != nil {
			svc.SetLoginFolders(&p)
		}
		if p.Loginless {
			svc.SetLoginless(&p)
		}
	}
	// A Bot of a container provider signs Claude Code in inside its workspace (LOGIN-11); the
	// host sandbox's Bots use the place's own login and have no such sign-in.
	if inBot := slices.DeleteFunc(slices.Clone(workspaces), func(p daemon.WorkspaceProvider) bool { return p.Name == hostProvider }); len(inBot) > 0 {
		svc.SetWorkspaceSigner(daemon.NewWorkspaceSigner(svc, inBot))
	}
	if unlinked != "" {
		// The place names the host sandbox as its default, so it says why it does not answer.
		svc.SetProvider(v1alpha1.Provider{Name: hostProvider, Message: unlinked})
	}
	// The browser of a Bot's screen target runs in a sandbox of the host sandbox's own kind, so it is
	// offered where that provider is linked; the pin's manager is given it once the pin is read.
	var screens *daemon.ScreenHub
	if slices.ContainsFunc(workspaces, func(p daemon.WorkspaceProvider) bool { return p.Name == hostProvider }) {
		screens = daemon.NewScreenHub(launcher, daemon.DefaultScreenRound)
		defer screens.Close()
		screens.Resume(ctx, svc, cfg.progress)
	}
	host, err := daemon.NewHostRunner(svc, daemon.HostRunnerOptions{
		Screens:     screens,
		Workspaces:  workspaces,
		ToolSockets: cfg.toolSocketDir,
		Executable:  executable,
		Dir:         cfg.hostDir,
		// Messages waiting for a Bot outlive a restart, so they are not among the runtime files.
		InboxDir:     daemon.InboxDir(cfg.options.StateDir),
		MessagesDir:  daemon.MessagesDir(cfg.options.StateDir),
		LoginFolders: cfg.loginsDir != "",
		Output:       os.Stderr,
		Logger:       cfg.options.Logger,
	})
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	serving <- host
	ctx, cancel := context.WithCancel(ctx)
	if err := cfg.launched.ready(ctx); err != nil {
		cancel()
		return errors.Join(err, listener.Close())
	}
	hosted := make(chan struct{})
	go func() {
		defer close(hosted)
		host.Run(ctx)
	}()
	defer func() {
		cancel()
		<-hosted
	}()
	go svc.Run(ctx)
	if cfg.options.Unisolates != nil {
		go holdIsolation(ctx, workspaces, svc.Unisolated, isolationRound, cfg.options.Logger)
	}
	if err := startBrowserPin(ctx, launcher, svc); err != nil {
		return errors.Join(err, listener.Close())
	}
	admission := daemon.NewAdmission(daemon.AdmissionOptions{
		Dir:         cfg.admitDir,
		Static:      append([]int{os.Geteuid()}, cfg.admitUIDs...),
		Socket:      cfg.apiSocket,
		SocketGroup: cfg.socketGroup >= 0,
		Logger:      cfg.options.Logger,
	})
	// Read before the first request, so that a restart admits as the directory does.
	admission.Refresh()
	go admission.Run(ctx)
	go manager.follow(ctx, cfg.apiSocket)
	records := daemon.NewRunRecords(svc, workspaces)
	go retryForgetting(ctx, records, forgetRound, cfg.options.Logger)
	served := []daemon.HandlerOption{
		daemon.WithMemory(daemon.NewMemory(svc, workspaces)), daemon.WithTurns(daemon.NewTurns(workspaces)),
		daemon.WithWorkFiles(daemon.NewWorkFiles(svc, workspaces)),
		daemon.WithGitHub(daemon.NewGitHub(svc, workspaces)),
		daemon.WithRunRecords(records), daemon.WithScreens(screens),
		daemon.WithFolders(daemon.NewFolders(svc, workspaces, launcher, screens)),
	}
	if downloads != nil {
		served = append(served, daemon.WithEngines(downloads))
	}
	return daemon.Serve(ctx, listener, daemon.NewHandler(svc, admission.UIDs, cfg.loginUIDs, cfg.options.Logger, served...))
}

// forgetRound is how often the daemon removes what a forgetting left queued: at its start, and after.
const forgetRound = 5 * time.Minute

// retryForgetting removes what is queued until ctx ends.
func retryForgetting(ctx context.Context, records daemon.RunRecords, every time.Duration, log *slog.Logger) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := records.Retry(ctx); err != nil && ctx.Err() == nil {
			log.Warn("opencode's sessions were not removed yet", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// stopCalls is how long a stop waits for the tool calls in hand, each of which ends by then.
const stopCalls = v1alpha1.ToolCallTimeout

// stopRenewals is how long a stop waits for a login that is being renewed, longer than any engine takes to
// give a renewal up. The unit's TimeoutStopSec= leaves room for both waits and what is ended between.
const stopRenewals = hostworkspace.EnoughWaits

// afterRenewals is ctx for what the daemon runs: it ends once ctx did and no engine is renewing its login,
// since an engine ended meanwhile loses it. The first time it also waits for finish. The function waits so again: what ctx ended took a while.
func afterRenewals(ctx context.Context, workspaces []daemon.WorkspaceProvider, finish func(context.Context), log *slog.Logger) (context.Context, func()) {
	renewed := func() {
		limit, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopRenewals)
		defer cancel()
		began := time.Now()
		for _, w := range workspaces {
			for _, p := range []any{w.Provider, w.Isolated} {
				if r, ok := p.(interface{ Renewed(context.Context) }); ok {
					r.Renewed(limit)
				}
			}
		}
		if limit.Err() != nil {
			log.Warn("the daemon stops while an engine may be renewing its login")
		} else if waited := time.Since(began); waited > time.Second {
			log.Info("the daemon stops after an engine renewed its login", "waited", waited)
		}
	}
	runs, cancel := context.WithCancel(context.WithoutCancel(ctx))
	context.AfterFunc(ctx, func() {
		limit, stop := context.WithTimeout(runs, stopCalls)
		defer stop()
		var ending sync.WaitGroup
		ending.Go(func() { finish(limit) })
		ending.Go(renewed)
		ending.Wait()
		cancel()
	})

	return runs, renewed
}

// The host sandbox is the provider that tells whose run a caller of the socket is part of (bot ADR 0152).
var _ daemon.CallerRuns = (*hostworkspace.Provider)(nil)

// openRunsOf is each linked provider that can run a workspace with no sandbox of its own.
func openRunsOf(linked []daemon.WorkspaceProvider) []daemon.OpenRuns {
	var out []daemon.OpenRuns
	for _, w := range linked {
		for _, p := range []workspace.Provider{w.Provider, w.Isolated} {
			if runs, ok := p.(daemon.OpenRuns); ok {
				out = append(out, runs)
			}
		}
	}

	return out
}

// switchersOf is each linked provider that seeds a running workspace from another engine account, the
// one with no network beside it included.
func switchersOf(linked []daemon.WorkspaceProvider) []daemon.AccountSwitcher {
	var switchers []daemon.AccountSwitcher
	for _, l := range linked {
		for _, p := range []any{l.Provider, l.Isolated} {
			if s, ok := p.(daemon.AccountSwitcher); ok {
				switchers = append(switchers, s)
			}
		}
	}

	return switchers
}

// containerConfig is the container provider's configuration for place. A container workspace gets no
// Claude login from the daemon (ADR 0077 decision 5).
func containerConfig(cfg daemonConfig, place string, network bool) containerworkspace.Config {
	return containerworkspace.Config{Host: cfg.containerHost, Place: place, HelperImage: cfg.helperImage, PublicNetwork: network, SocketRoot: cfg.toolSocketDir}
}

// checkClaudeAccountsDir makes the folder of the further Claude accounts if it is not there, mode 0700,
// and refuses one that is a link, no folder, or open to another account: each folder in it holds
// a login, which no other account may reach.
func checkClaudeAccountsDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("--claude-accounts-dir: %w", err)
	}
	info, err := os.Lstat(dir)
	switch {
	case err != nil:
		return fmt.Errorf("--claude-accounts-dir: %w", err)
	case !info.IsDir():
		return fmt.Errorf("--claude-accounts-dir %s is not a folder (a link is not followed)", dir)
	case info.Mode().Perm()&0o077 != 0:
		return fmt.Errorf("--claude-accounts-dir %s is mode %04o: make it 0700, the daemon's account's alone", dir, info.Mode().Perm())
	}

	return nil
}
