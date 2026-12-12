package main

import (
	"os"
	"path/filepath"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// loginScratch is the daemon's own folder a further account's token is held in while the store takes
// it: under the state dir, not the system's shared temporary folder.
func loginScratch(cfg daemonConfig) string {
	return filepath.Join(cfg.options.StateDir, "login-scratch")
}

// loginRunner runs the place's login: on the host in a sandbox of its own wherever the daemon runs
// the host sandbox, whose workspaces run as the daemon's account and read the token it writes, and
// in a container of the harness's image otherwise, whose workspaces run as that image's uid
// (ADR 0058, ADR 0062).
func loginRunner(cfg daemonConfig) (daemon.LoginHarness, error) {
	if !hostSignsLogin(cfg) {
		return loginrun.New(loginrun.Config{
			Harness: loginHarness, Image: cfg.workspaceImages[loginHarness],
			Store: cfg.userLoginDir, Scratch: loginScratch(cfg), EngineHost: cfg.containerHost,
			Logger: cfg.options.Logger,
		})
	}
	return loginrun.NewHost(loginrun.HostConfig{
		Harness: loginHarness, Store: cfg.userLoginDir, Scratch: loginScratch(cfg), Claude: cfg.loginClaude,
		Sandbox: hostworkspace.SandboxConfig{RuntimeDir: os.TempDir(), HelperArgs: []string{guestCommand}},
		Logger:  cfg.options.Logger,
	})
}

// engineLoginHarnesses are the engines whose own login the daemon runs (ADR 0068).
var engineLoginHarnesses = []string{"codex", "opencode"}

// engineLoginRunner runs an engine's own device sign-in on the host in a sandbox of its own and
// keeps the login in the engine's folder of --engine-login-dir (ADR 0068).
func engineLoginRunner(cfg daemonConfig, harness string) (daemon.LoginHarness, error) {
	return loginrun.NewEngine(loginrun.EngineConfig{
		Harness: harness, Store: cfg.sandbox.engineLoginDir,
		Sandbox: hostworkspace.SandboxConfig{RuntimeDir: os.TempDir(), HelperArgs: []string{guestCommand}},
		Logger:  cfg.options.Logger,
	})
}
