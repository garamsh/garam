package main

import (
	"os"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// loginRunner runs the place's login: in a container of the harness's image where the daemon links
// the container provider, whose workspaces run as that image's uid, and on the host in a sandbox of
// its own where it links none, so that the host sandbox's workspaces, which run as the daemon's
// account, read the token it writes (ADR 0058, ADR 0062).
func loginRunner(cfg daemonConfig) (daemon.LoginHarness, error) {
	if cfg.containerHost != "" {
		return loginrun.New(loginrun.Config{
			Harness: loginHarness, Image: cfg.workspaceImages[loginHarness],
			Store: cfg.userLoginDir, EngineHost: cfg.containerHost,
			Logger: cfg.options.Logger,
		})
	}
	return loginrun.NewHost(loginrun.HostConfig{
		Harness: loginHarness, Store: cfg.userLoginDir, Claude: cfg.loginClaude,
		Sandbox: hostworkspace.SandboxConfig{RuntimeDir: os.TempDir(), HelperArgs: []string{guestCommand}},
		Logger:  cfg.options.Logger,
	})
}
