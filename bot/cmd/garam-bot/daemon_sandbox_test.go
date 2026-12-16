package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// sandboxed is a PC's daemon config with the host sandbox's adapter at entrypoint.
func sandboxed(kind, entrypoint string) daemonConfig {
	var cfg daemonConfig
	cfg.options.Kind = kind
	cfg.sandbox.entrypoint, cfg.sandbox.acpEntrypoint = entrypoint, entrypoint
	cfg.sandbox.runtimeDir = filepath.Join(systemRuntimeDir, "sandbox")
	return cfg
}

// anAdapter is an executable file standing for the claude-code adapter.
func anAdapter(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude-adapter")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700))
	return path
}

func TestHostSandboxOf_RefusesDeveloperModeWithNoSandboxToRunItsWorkspaces(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	cfg.sandbox.developerMode, cfg.sandbox.off = true, true
	_, _, err := hostSandboxOf(cfg)
	assert.ErrorContains(t, err, "--no-host-sandbox turns off")

	cfg = sandboxed(v1alpha1.PlaceMvmdHost, anAdapter(t))
	cfg.sandbox.developerMode = true
	_, _, err = hostSandboxOf(cfg)
	assert.ErrorContains(t, err, "a pc's alone")
}

func TestHostSandboxOf_LinksNoneAtAMvmdHostOrWhereItIsTurnedOff(t *testing.T) {
	for name, cfg := range map[string]daemonConfig{
		"a mvmd host": sandboxed(v1alpha1.PlaceMvmdHost, anAdapter(t)),
		"turned off": func() daemonConfig {
			cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
			cfg.sandbox.off = true
			return cfg
		}(),
	} {
		linked, why, err := hostSandboxOf(cfg)
		require.NoError(t, err, name)
		assert.False(t, linked, name)
		assert.Empty(t, why, "nothing is missing where the sandbox is not wanted: "+name)
	}
}

func TestHostSandboxOf_SaysWhyAPCCannotRunIt(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, filepath.Join(t.TempDir(), "no-adapter"))
	linked, why, err := hostSandboxOf(cfg)
	require.NoError(t, err, "a PC that lacks what the sandbox needs still starts")
	assert.False(t, linked)
	assert.NotEmpty(t, why)
	if hostSandboxMissing(sandboxed(v1alpha1.PlacePC, anAdapter(t)).sandbox) == "" {
		assert.Contains(t, why, "no-adapter", "the one thing missing is the adapter")
	}
}

func TestDaemonOptions_GivesTheHostSandboxThePCsDefaultWorkspaces(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	if why := hostSandboxMissing(cfg.sandbox); why != "" {
		t.Skip("this host cannot run the host sandbox: " + why)
	}
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Equal(t, map[string]map[string]string{hostProvider: hostImages()}, opts.WorkspaceProviders)

	// The control: turned off, the PC links no provider.
	cfg.sandbox.off = true
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.Empty(t, opts.WorkspaceProviders)
}

func TestHostImages_NameEveryHarnessTheHostSandboxRuns(t *testing.T) {
	assert.Equal(t, map[string]string{"claude-code": "", "codex": "", "opencode": "", "antigravity": ""}, hostImages())
}

func TestHostEngines_RunTheACPAdapterWithTheHarnessAndKeepEachLoginApart(t *testing.T) {
	sb := sandboxConfig{acpEntrypoint: defaultSandboxACPEntrypoint, engineLoginDir: "/var/lib/garam-bot/engines"}
	engines := hostEngines(sb)
	require.Len(t, engines, 3)
	stores := map[string]bool{}
	for h, e := range engines {
		assert.Equal(t, []string{defaultSandboxACPEntrypoint, h}, e.Entrypoint)
		if h == "antigravity" {
			assert.Nil(t, e.Login, "its login location is not known, so none is copied")
			continue
		}
		require.NotNil(t, e.Login)
		assert.Equal(t, "/var/lib/garam-bot/engines/"+h, e.Login.Store)
		assert.Equal(t, []string{"auth.json"}, e.Login.Files)
		assert.Equal(t, "/var/lib/garam-bot/engines/accounts/"+h, e.Login.Accounts, "the accounts are the daemon's own, beside the store")
		stores[e.Login.Store] = true
	}
	assert.Len(t, stores, 2, "no two harnesses share a store")

	for _, e := range hostEngines(sandboxConfig{acpEntrypoint: "/a"}) {
		assert.Nil(t, e.Login, "no login folder, no login")
	}
}

func TestDaemonOptions_ReportsDeveloperModeOnlyWhereTheHostSandboxIsLinked(t *testing.T) {
	cfg := sandboxed(v1alpha1.PlacePC, anAdapter(t))
	cfg.options.StateDir = filepath.Join(t.TempDir(), "state")
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.False(t, opts.DeveloperMode, "off unless the flag is given")

	cfg.sandbox.developerMode = true
	opts, err = daemonOptions(cfg)
	require.NoError(t, err)
	assert.True(t, opts.DeveloperMode, "--sandbox-developer-mode reaches the place's answer (PLACE-2)")
}
