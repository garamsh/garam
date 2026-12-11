package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// TestDaemonOptions_TheVersionReachesDiscovery holds garam-bot#1449's version item: the package
// build's version reaches the daemon's discovery, where the daemon reported "(devel)".
func TestDaemonOptions_TheVersionReachesDiscovery(t *testing.T) {
	was := version
	version = "1.2.3"
	t.Cleanup(func() { version = was })

	cfg := daemonConfig{}
	cfg.options.Kind = v1alpha1.PlacePC
	cfg.options.StateDir = filepath.Join(t.TempDir(), "state")
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	svc, err := daemon.NewService(opts)
	require.NoError(t, err)
	assert.Equal(t, "1.2.3", svc.Versions().Daemon.Version)
}

// TestDaemonOptions_ChecksALoginThePlaceKeeps drives the daemon's own option assembly: a place that
// names a login folder keeps the claude-code login and checks it (LOGIN-2, garam-bot#1464).
func TestDaemonOptions_ChecksALoginThePlaceKeeps(t *testing.T) {
	cfg := daemonConfig{
		userLoginDir:    "/var/lib/garam-bot-login",
		containerHost:   "unix:///run/user/1000/podman/podman.sock",
		helperImage:     "helper@sha256:0",
		workspaceImages: map[string]string{loginHarness: "claude-code@sha256:0"},
		loginUIDs:       []int{1000},
	}
	cfg.sandbox.off = true
	cfg.options.Kind = v1alpha1.PlacePC
	cfg.options.StateDir = "/var/lib/garam-bot-daemon"
	was := version
	version = "1.2.3"
	t.Cleanup(func() { version = was })
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	require.Len(t, opts.LoginHarnesses, 1, "the place keeps the claude-code login")
	assert.True(t, opts.LoginChecks, "the daemon checks a login it keeps (LOGIN-2)")
	assert.Equal(t, []int{1000}, opts.LoginOwners)
	assert.Equal(t, "1.2.3", opts.Version, "the packaged daemon reports the package version (garam-bot#1449)")
}

// TestDaemonOptions_KeepsNoLoginWithoutAFolder is the control: a place that names no login folder
// keeps no login and runs no check.
func TestDaemonOptions_KeepsNoLoginWithoutAFolder(t *testing.T) {
	cfg := daemonConfig{loginUIDs: []int{1000}}
	cfg.options.Kind = v1alpha1.PlacePC
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Empty(t, opts.LoginHarnesses)
	assert.False(t, opts.LoginChecks)
}

// TestDaemonOptions_SignsInOnTheHostWhereItRunsTheHostSandbox holds that a place with a login
// folder signs it in on the host wherever it runs the host sandbox (ADR 0062), the container provider
// beside it or not, and the host runner makes the store as the daemon's account; the control, with
// the host sandbox off, leaves the store to the engine and makes nothing.
func TestDaemonOptions_SignsInOnTheHostWhereItRunsTheHostSandbox(t *testing.T) {
	container := func() daemonConfig {
		cfg := daemonConfig{
			userLoginDir:    filepath.Join(t.TempDir(), "login"),
			containerHost:   "unix:///run/user/1000/podman/podman.sock",
			helperImage:     "helper@sha256:0",
			workspaceImages: map[string]string{loginHarness: "claude-code@sha256:0"},
			loginUIDs:       []int{1000},
		}
		cfg.options.Kind = v1alpha1.PlacePC
		return cfg
	}
	host := daemonConfig{userLoginDir: filepath.Join(t.TempDir(), "login"), loginUIDs: []int{1000}}
	host.options.Kind = v1alpha1.PlacePC
	both := container()
	for name, cfg := range map[string]daemonConfig{"the host sandbox alone": host, "beside the container provider": both} {
		// The host's sandbox may be refused here, as to root or without bubblewrap; the runner makes
		// the store before it asks for the sandbox.
		_, _ = daemonOptions(cfg)
		assert.DirExists(t, cfg.userLoginDir, "the host runner made the store, %s", name)
	}

	off := container()
	off.sandbox.off = true
	opts, err := daemonOptions(off)
	require.NoError(t, err)
	require.Len(t, opts.LoginHarnesses, 1)
	assert.NoDirExists(t, off.userLoginDir, "the container runner makes no store")
}
