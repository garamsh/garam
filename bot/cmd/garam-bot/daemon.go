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
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/containerworkspace"
)

// daemonConfig is what the daemon subcommand's flags set.
type daemonConfig struct {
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
	// The host folder holding the user's login, empty where no workspace gets one (ADR 0056).
	userLoginDir string
	// The host folder of the further Claude accounts, one folder of a token each, which the daemon
	// writes (ADR 0073); empty, a claude-code workspace is given the whole of userLoginDir.
	claudeAccountsDir string
	// The uids the place names as its login's (T-5); none, no peer reaches a login.
	loginUIDs []int
	// The host's claude program a login on the host runs (ADR 0062); empty, claude on the PATH.
	loginClaude string
}

// loginHarness is the one harness whose workspaces get the user's login folder, which holds a
// Claude Code login.
const loginHarness = "claude-code"

// newDaemonCommand returns the "garam-bot daemon" subcommand: it serves one place's local API,
// interface 12, on its socket (ADR 0051).
func newDaemonCommand() *cobra.Command {
	var cfg daemonConfig
	command := &cobra.Command{
		Use:   "daemon",
		Short: "Serve one place's local API on its socket, and run its Bots in one host child \"garam-bot run\"",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(command.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			cfg.options.Logger = slog.New(slog.NewJSONHandler(os.Stderr, nil))
			return runDaemon(ctx, cfg)
		},
	}
	flags := command.Flags()
	flags.StringVar(&cfg.apiSocket, "api-socket", v1alpha1.DefaultSocket, "the socket the local API is served on (T-2)")
	flags.IntVar(&cfg.socketGroup, "socket-group", -1, "the group the socket is shared with, mode 0660; unset, the socket is the daemon's account's alone, mode 0600 (T-3)")
	flags.IntSliceVar(&cfg.admitUIDs, "admit-uid", nil, "a uid admitted to the socket besides the daemon's own, repeated for each (T-4)")
	flags.StringVar(&cfg.admitDir, "admit-dir", "", "a directory of one file per admitted uid, named by the uid, read again every second; each such uid is also let reach the socket by a POSIX ACL (T-3, T-4)")
	flags.StringVar(&cfg.options.StateDir, "state-dir", "/var/lib/garam-bot-daemon", "the directory what the place keeps across a restart is written to, the daemon's account's alone (DMN-4)")
	flags.StringVar(&cfg.options.DeclarationsDir, "declarations-dir", "/etc/garam-bot-daemon/declarations", "the directory of declaration files, one object each, read again as it changes (DMN-5)")
	flags.StringVar(&cfg.options.BindingsDir, "bindings-dir", "/etc/garam-bot-daemon/bindings", "the directory of binding files, one JSON binding each, read again as it changes (BIND-3)")
	flags.StringVar(&cfg.options.Namespace, "namespace", "default", "the one namespace the place holds (OBJ-1)")
	flags.StringVar(&cfg.options.Kind, "kind", v1alpha1.PlacePC, "the place's kind: pc or mvmdHost (PLACE-1)")
	flags.StringVar(&cfg.hostDir, "host-dir", "/run/garam-bot-daemon/host", "the directory of the host child's files: the trust and credential it reaches the daemon with, and its status; the daemon's account's alone")
	flags.StringVar(&cfg.toolSocketDir, "tool-socket-dir", "/run/garam-bot-daemon/tools", "the directory the daemon makes each workspace's tool sockets under, a directory each that the workspace binds at /run/garam-tools, where its Bot reaches its garam-mode tools; empty, a Bot reaches none")
	flags.StringVar(&cfg.containerHost, "container-host", "", "the container engine's socket, such as unix:///run/user/1000/podman/podman.sock, that the Bots' workspaces run on")
	flags.StringVar(&cfg.helperImage, "workspace-helper-image", "", "the workspace file helper's image, repository@sha256:<digest>")
	flags.StringToStringVar(&cfg.workspaceImages, "workspace-image", nil, "the image of a harness's workspaces, harness=image, repeated for each; with --container-host and --workspace-helper-image, or none of the three, and then the daemon serves no workspaces")

	flags.BoolVar(&cfg.sandbox.off, "no-host-sandbox", false, "link no host sandbox: at a pc the daemon runs a Bot's workspace on the host in a bubblewrap and Landlock sandbox, provider "+hostProvider+", unless this is given")
	flags.StringVar(&cfg.sandbox.entrypoint, "sandbox-entrypoint", defaultSandboxEntrypoint, "the claude-code adapter each host sandbox workspace starts, which runs the claude command it finds on the host")
	flags.StringVar(&cfg.sandbox.acpEntrypoint, "sandbox-acp-entrypoint", defaultSandboxACPEntrypoint, "the ACP adapter each host sandbox workspace of the codex, opencode and antigravity harnesses starts, run with the harness's name")
	flags.StringVar(&cfg.sandbox.engineLoginDir, "engine-login-dir", "", "the folder that holds the owner's own login for each of codex and opencode, one folder of the harness's name each, made with the engine's own login command (ADR 0064); a host sandbox workspace of a harness gets a private copy of its folder alone")
	flags.StringSliceVar(&cfg.sandbox.readOnly, "sandbox-read-only", nil, "a host path each host sandbox workspace sees read-only at the same path beside the system's, such as the folder claude is installed in, repeated for each")
	flags.StringVar(&cfg.sandbox.runtimeDir, "sandbox-runtime-dir", defaultSandboxRuntimeDir, "the folder of the host sandbox's sockets, the daemon's account's alone, short enough for a socket's path")
	flags.BoolVar(&cfg.sandbox.developerMode, "sandbox-developer-mode", false, "developer mode: run the host sandbox's workspaces on the host with no sandbox, every file and address the daemon's account reaches open to them; off by default, and no declaration turns it on")
	flags.BoolVar(&cfg.workspaceNetwork, "workspace-network", false, "give each workspace made from then on the public IPv4 internet, and no private, link-local or host address; off, a workspace has no network")
	flags.StringVar(&cfg.claudeAccountsDir, "claude-accounts-dir", "", "the folder the daemon keeps the further Claude accounts in, one folder of a long-lived token each, outside --user-login-dir; a claude-code workspace, of the host sandbox or a container, then sees a folder of its own with the token of the account the daemon chose, and a Bot can move between accounts (ADR 0070, ADR 0073, ADR 0076); needs --user-login-dir")
	flags.StringVar(&cfg.userLoginDir, "user-login-dir", "", "the place's login store, a folder of the host the daemon writes the place owner's long-lived Claude token to, mounted read-only into each claude-code workspace made from then on, whose processes can read the token; only at a pc")
	flags.StringVar(&cfg.loginClaude, "login-claude", "", "the host's claude program the daemon signs the place's login in with where it links no container provider, in a sandbox of its own; empty, claude on the daemon's PATH")
	flags.IntSliceVar(&cfg.loginUIDs, "login-uid", nil, "a uid the place names as its login's, repeated for each (T-5); a login is served to these uids alone, and the connector's own uid is refused")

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

// hostSignsLogin reports whether the daemon signs the place's login in on the host: wherever it runs
// the host sandbox, which is at a PC unless --no-host-sandbox is given. The token is then the daemon's
// account's, which the host sandbox's workspaces run as, and no container workspace gets the store:
// a container's harness runs as the image's uid, which cannot read it (ADR 0062).
func hostSignsLogin(cfg daemonConfig) bool {
	return cfg.userLoginDir != "" && !cfg.sandbox.off && cfg.options.Kind == v1alpha1.PlacePC
}

// loginImageOf is the image whose container workspaces get the user's login folder, empty where cfg
// names no folder or the host signs the login in. set counts the container provider's flags given.
func loginImageOf(cfg daemonConfig, set int) (string, error) {
	if cfg.claudeAccountsDir != "" && cfg.userLoginDir == "" {
		return "", errors.New("--claude-accounts-dir needs --user-login-dir")
	}
	if cfg.userLoginDir == "" {
		return "", nil
	}
	// A subscription login is accepted at a PC alone (interface 2's MODEL-1).
	if cfg.options.Kind != v1alpha1.PlacePC {
		return "", errors.New("--user-login-dir is a pc's alone")
	}
	if hostSignsLogin(cfg) {
		return "", nil
	}
	if set == 0 {
		return "", errors.New("--user-login-dir with --no-host-sandbox needs --container-host, --workspace-helper-image and --workspace-image")
	}
	image := cfg.workspaceImages[loginHarness]
	if image == "" && set == 3 {
		return "", fmt.Errorf("--user-login-dir needs --workspace-image %s=IMAGE", loginHarness)
	}

	return image, nil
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
// it is turned off or cannot run there, and the container provider where its flags are given. It
// cuts off, until closed, what the container provider holds of a network or login folder the place
// has turned off. unlinked names the host sandbox's reason where it is on and could not be linked.
func workspacesOf(ctx context.Context, cfg daemonConfig, place string) (linked []daemon.WorkspaceProvider, closeAll func() error, unlinked string, err error) {
	set := containerSet(cfg)
	loginImage, err := loginImageOf(cfg, set)
	if err != nil {
		return nil, nil, "", err
	}
	if set != 0 && set != 3 {
		return nil, nil, "", errors.New("--container-host, --workspace-helper-image and --workspace-image are set together")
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
		host, closeHost, err := linkHostSandbox(cfg, place)
		if err != nil {
			why = err.Error()
			cfg.options.Logger.Warn("the host sandbox is not linked; a Bot whose class names it has no workspace", "error", err)
		} else {
			linked, closers = append(linked, host), append(closers, closeHost)
		}
	}
	if set == 3 {
		container, closeContainer, err := linkContainer(ctx, cfg, place, loginImage)
		if err != nil {
			return nil, nil, "", errors.Join(err, closeAll())
		}
		linked, closers = append(linked, container), append(closers, closeContainer)
	}
	return linked, closeAll, why, nil
}

// linkContainer links the container provider cfg's flags name, and the one with no network beside it
// where the place's network is on.
func linkContainer(ctx context.Context, cfg daemonConfig, place, loginImage string) (daemon.WorkspaceProvider, func() error, error) {
	link := func(place string, network bool) (*containerworkspace.Provider, error) {
		return containerworkspace.New(containerConfig(cfg, place, network, loginImage))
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
	opts := cfg.options
	opts.Version = version
	opts.WorkspaceNetwork = cfg.workspaceNetwork
	opts.WorkspaceProviders = map[string]map[string]string{}
	if containerSet(cfg) == 3 {
		opts.WorkspaceProviders[containerProvider] = cfg.workspaceImages
	}
	sandbox, _, err := hostSandboxOf(cfg)
	if err != nil {
		return daemon.Options{}, err
	}
	if sandbox {
		opts.WorkspaceProviders[hostProvider] = hostImages()
		opts.DeveloperMode = cfg.sandbox.developerMode
	}
	// A login is the place owner's, and the connector that reaches everything else is refused it
	// (T-5, CLI-11).
	if err := daemon.RefuseConnectorLoginOwner(cfg.loginUIDs); err != nil {
		return daemon.Options{}, err
	}
	opts.LoginOwners = cfg.loginUIDs
	if cfg.userLoginDir != "" {
		runner, err := loginRunner(cfg)
		if err != nil {
			return daemon.Options{}, err
		}
		opts.LoginHarnesses = []daemon.LoginHarness{runner}
	}
	// The host sandbox's engines are signed in with the engine's own device login, into the folder
	// --engine-login-dir names (ADR 0068).
	if cfg.claudeAccountsDir != "" {
		if err := checkClaudeAccountsDir(cfg.claudeAccountsDir); err != nil {
			return daemon.Options{}, err
		}
	}
	if cfg.claudeAccountsDir != "" || (sandbox && cfg.sandbox.engineLoginDir != "") {
		opts.Accounts = accounts.Open(cfg.sandbox.engineLoginDir, nil).WithClaude(cfg.userLoginDir, cfg.claudeAccountsDir)
		if sandbox && cfg.sandbox.engineLoginDir != "" {
			for _, h := range engineLoginHarnesses {
				runner, err := engineLoginRunner(cfg, h)
				if err != nil {
					return daemon.Options{}, err
				}
				opts.LoginHarnesses = append(opts.LoginHarnesses, runner)
			}
		}
	}
	opts.LoginChecks = len(opts.LoginHarnesses) > 0
	return opts, nil
}

// runDaemon serves the place cfg names until ctx ends. The place is started before the socket is
// made, so that a client never reaches a socket whose place is not read yet. It returns once the host
// child has ended too.
func runDaemon(ctx context.Context, cfg daemonConfig) error {
	opts, err := daemonOptions(cfg)
	if err != nil {
		return err
	}
	cfg.options = opts
	svc, err := daemon.NewService(cfg.options)
	if err != nil {
		return fmt.Errorf("start the place: %w", err)
	}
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
	defer func() { _ = closeProvider() }()
	svc.SetAccountSwitchers(switchersOf(workspaces))
	if unlinked != "" {
		// The place names the host sandbox as its default, so it says why it does not answer.
		svc.SetProvider(v1alpha1.Provider{Name: hostProvider, Message: unlinked})
	}
	host, err := daemon.NewHostRunner(svc, daemon.HostRunnerOptions{
		Workspaces:  workspaces,
		ToolSockets: cfg.toolSocketDir,
		Executable:  executable,
		Dir:         cfg.hostDir,
		// Messages waiting for a Bot outlive a restart, so they are not among the runtime files.
		InboxDir:    daemon.InboxDir(cfg.options.StateDir),
		MessagesDir: daemon.MessagesDir(cfg.options.StateDir),
		Output:      os.Stderr,
		Logger:      cfg.options.Logger,
	})
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	ctx, cancel := context.WithCancel(ctx)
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
	return daemon.Serve(ctx, listener, daemon.NewHandler(svc, admission.UIDs, cfg.loginUIDs, cfg.options.Logger,
		daemon.WithMemory(daemon.NewMemory(svc, workspaces))))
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

// containerConfig is the container provider's configuration for place. The login folder and the
// accounts go to it only where a container signs the login in, so loginImage is not empty: where the
// host signs it in, the login is the daemon's account's, which no container reads.
func containerConfig(cfg daemonConfig, place string, network bool, loginImage string) containerworkspace.Config {
	conf := containerworkspace.Config{Host: cfg.containerHost, Place: place, HelperImage: cfg.helperImage, PublicNetwork: network, LoginImage: loginImage}
	if loginImage != "" {
		conf.LoginDir = cfg.userLoginDir
		if cfg.claudeAccountsDir != "" {
			conf.ClaudeAccounts, conf.TokenDir = cfg.claudeAccountsDir, claudeTokenDir(cfg)
		}
	}

	return conf
}

// claudeTokenDir is the daemon's folder the container workspaces' token folders are made in (bot ADR
// 0076): under the accounts folder, whose store skips a name with a dot.
func claudeTokenDir(cfg daemonConfig) string {
	return filepath.Join(cfg.claudeAccountsDir, ".workspaces")
}

// checkClaudeAccountsDir makes the folder of the further Claude accounts if it is not there, mode 0700,
// and refuses one that is a link, no folder, or open to another account: the ids in it are digests of
// tokens, and a token's file must not be reachable by a workspace's account.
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
