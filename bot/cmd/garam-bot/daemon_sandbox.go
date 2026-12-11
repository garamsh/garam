package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// hostProvider is the name of the host sandbox provider, as a WorkspaceClass names it (ADR 0220).
const hostProvider = "host-sandbox"

// The host sandbox's defaults, where the package installs the adapter and the unit makes its
// runtime folder.
const (
	defaultSandboxEntrypoint = "/usr/lib/garam-bot/claude-adapter"
	defaultSandboxRuntimeDir = "/run/garam-bot-daemon/sandbox"
)

// sandboxConfig is what the daemon's flags set of the host sandbox.
type sandboxConfig struct {
	// off turns the host sandbox off; at a PC it is linked unless this is set (ADR 0220 decision 3).
	off bool
	// entrypoint is the harness's adapter each workspace starts.
	entrypoint string
	// readOnly are host paths each workspace sees read-only at the same path, such as the folder
	// the harness is installed in.
	readOnly []string
	// runtimeDir is the folder of the sockets the provider serves each workspace on.
	runtimeDir string
	// developerMode runs the host sandbox's workspaces with no sandbox (ADR 0220 decision 4).
	developerMode bool
}

// hostImages is the host sandbox's one harness, run from the host's own tools with no image: its
// entrypoint is that harness's adapter.
func hostImages() map[string]string { return map[string]string{loginHarness: ""} }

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
// the daemon can see before it links it.
func hostSandboxMissing(sb sandboxConfig) string {
	switch {
	case runtime.GOOS != "linux":
		return "the host sandbox runs on Linux alone"
	case os.Geteuid() == 0:
		return "the host sandbox does not run as root"
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		return "bubblewrap (bwrap) is not installed"
	}
	if info, err := os.Stat(sb.entrypoint); err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return fmt.Sprintf("the adapter %s is not an executable file", sb.entrypoint)
	}
	// One sandbox built as a workspace's is, so that a kernel or a unit that refuses it is reported
	// at the daemon's start and not at a workspace's.
	sandbox, err := hostworkspace.NewSandbox(hostworkspace.SandboxConfig{RuntimeDir: sb.runtimeDir, HelperArgs: []string{guestCommand}})
	if err != nil {
		return err.Error()
	}
	if err := sandbox.Check(); err != nil {
		return "bubblewrap cannot build the host sandbox here: " + err.Error()
	}
	return ""
}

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
	link := func(place string, network bool) (*hostworkspace.Provider, error) {
		return hostworkspace.New(hostworkspace.Config{
			Place:         place,
			StateDir:      filepath.Join(cfg.options.StateDir, hostProvider),
			RuntimeDir:    sb.runtimeDir,
			HelperArgs:    []string{guestCommand},
			Entrypoint:    []string{sb.entrypoint},
			ReadOnly:      sb.readOnly,
			PublicNetwork: network,
			LoginDir:      cfg.userLoginDir,
			Unsandboxed:   sb.developerMode,
			Logger:        cfg.options.Logger,
		})
	}
	provider, err := link(place, cfg.workspaceNetwork && !sb.developerMode)
	if err != nil {
		return daemon.WorkspaceProvider{}, nil, fmt.Errorf("link the host sandbox: %w", err)
	}
	linked := daemon.WorkspaceProvider{Name: hostProvider, Provider: provider, Images: hostImages()}
	if cfg.workspaceNetwork && !sb.developerMode {
		isolated, err := link(place+isolatedPlaceSuffix, false)
		if err != nil {
			return daemon.WorkspaceProvider{}, nil, errors.Join(fmt.Errorf("link the host sandbox with no network: %w", err), provider.Close())
		}
		linked.Isolated = isolated
		// Closing ends every workspace's process; each recorded as running starts again with the
		// daemon's next start.
		return linked, func() error { return errors.Join(isolated.Close(), provider.Close()) }, nil
	}
	return linked, provider.Close, nil
}
