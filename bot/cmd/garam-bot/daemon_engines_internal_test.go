package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnginesOf(t *testing.T) {
	state := t.TempDir()
	given := func(dir string) daemonConfig {
		var cfg daemonConfig
		cfg.options.StateDir = state
		cfg.loginsDir = filepath.Join(state, "logins")
		cfg.sandbox.runtimeDir = filepath.Join(state, "run")
		cfg.sandbox.enginesDir = dir

		return cfg
	}

	none, err := enginesOf(given(""))
	require.NoError(t, err)
	assert.Nil(t, none)
	manager, err := enginesOf(given(filepath.Join(state, "engines")))
	require.NoError(t, err)
	assert.NotEmpty(t, manager.Engines())

	off := given(filepath.Join(state, "engines"))
	off.sandbox.off = true
	_, err = enginesOf(off)
	require.Error(t, err)
	for _, dir := range []string{
		"engines", "/", state + "/engines/../engines",
		// Each holds, or lies in, what a Bot writes.
		state, filepath.Join(state, hostProvider, "engines"), filepath.Join(state, "logins"),
		filepath.Join(state, "run", "engines"),
	} {
		_, err := enginesOf(given(dir))
		assert.Error(t, err, dir)
	}
}

// What Bots write is told apart from the engines' folder by where links lead too, and the folder must be
// the daemon's own.
func TestEnginesOf_LinksAndPermissions(t *testing.T) {
	state := t.TempDir()
	logins := filepath.Join(state, "logins")
	require.NoError(t, os.Mkdir(logins, 0o700))
	var cfg daemonConfig
	cfg.options.StateDir = state
	cfg.loginsDir = logins

	cfg.sandbox.enginesDir = filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(logins, cfg.sandbox.enginesDir))
	_, err := enginesOf(cfg)
	assert.ErrorContains(t, err, "which a Bot writes")

	cfg.sandbox.enginesDir = t.TempDir()
	require.NoError(t, os.Chmod(cfg.sandbox.enginesDir, 0o777))
	_, err = enginesOf(cfg)
	assert.ErrorContains(t, err, "no one else writes")
	require.NoError(t, os.Chmod(cfg.sandbox.enginesDir, 0o700))
	_, err = enginesOf(cfg)
	assert.NoError(t, err)
}

// A daemon that refuses isolation off gives its sandbox nothing that runs a Bot without.
func TestUnisolatesOf(t *testing.T) {
	var cfg daemonConfig
	cfg.options.Unisolates = func(string) bool { return true }
	assert.NotNil(t, unisolatesOf(cfg))

	cfg.options.IsolationRefused = true
	assert.Nil(t, unisolatesOf(cfg))
}

// No Bot is given a folder of the place that holds the engines, and a daemon given none changes nothing.
func TestHostSandboxConfig_Engines(t *testing.T) {
	var cfg daemonConfig
	cfg.options.StateDir = t.TempDir()
	without := hostSandboxConfig(cfg, "pc", false)
	assert.Nil(t, without.Fetched)

	cfg.sandbox.enginesDir = filepath.Join(cfg.options.StateDir, "engines")
	manager, err := enginesOf(cfg)
	require.NoError(t, err)
	cfg.sandbox.engines = manager
	with := hostSandboxConfig(cfg, "pc", false)
	assert.NotNil(t, with.Fetched)
	assert.Equal(t, append(without.Hidden, cfg.sandbox.enginesDir), with.Hidden)
}
