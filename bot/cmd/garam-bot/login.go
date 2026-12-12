package main

import (
	"os"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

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
