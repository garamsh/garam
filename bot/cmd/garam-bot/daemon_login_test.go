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

// TestDaemonOptions_KeepsNoClaudeLoginOfItsOwn holds that a place that names a Claude folder runs no
// Claude login of the daemon's: the person signs in with Claude Code's own login, and the daemon reads
// and writes nothing in the folder (bot ADR 0077).
func TestDaemonOptions_KeepsNoClaudeLoginOfItsOwn(t *testing.T) {
	cfg := daemonConfig{
		userLoginDir:  filepath.Join(t.TempDir(), "pc-claude"),
		containerHost: "unix:///run/user/1000/podman/podman.sock",
		helperImage:   "helper@sha256:0",
		loginUIDs:     []int{1000},
	}
	cfg.sandbox.off = true
	cfg.options.Kind = v1alpha1.PlacePC
	cfg.options.StateDir = "/var/lib/garam-bot-daemon"
	was := version
	version = "1.2.3"
	t.Cleanup(func() { version = was })
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Nil(t, opts.ClaudeSigner, "a place that names no folder of further Claude accounts runs no Claude sign-in")
	assert.Equal(t, []int{1000}, opts.LoginOwners)
	assert.Equal(t, "1.2.3", opts.Version, "the packaged daemon reports the package version (garam-bot#1449)")
	assert.NoDirExists(t, cfg.userLoginDir, "the daemon makes nothing in the PC's folder")
}

// TestDaemonOptions_KeepsNoLoginWithoutAFolder is the control: a place that names no login folder
// keeps no login.
func TestDaemonOptions_KeepsNoLoginWithoutAFolder(t *testing.T) {
	cfg := daemonConfig{loginUIDs: []int{1000}}
	cfg.options.Kind = v1alpha1.PlacePC
	opts, err := daemonOptions(cfg)
	require.NoError(t, err)
	assert.Nil(t, opts.ClaudeSigner)
	assert.Nil(t, opts.Accounts)
}
