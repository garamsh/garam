package main

import (
	"os"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// loginRunner runs the place's login: on the host in a sandbox of its own wherever the daemon runs
// the host sandbox, whose workspaces run as the daemon's account and read the token it writes, and
// in a container of the harness's image otherwise, whose workspaces run as that image's uid
// (ADR 0058, ADR 0062).
func loginRunner(cfg daemonConfig) (daemon.LoginHarness, error) {
	if !hostSignsLogin(cfg) {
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
