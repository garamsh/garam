package main

import (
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
